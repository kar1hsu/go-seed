// Package jobs runs recoverable system use cases shared by workers and integration tests.
package jobs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"github.com/zeromicro/go-zero/core/logx"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type Service struct {
	store         *repository.FilesTasks
	rbac          *repository.RBAC
	auth          *authorization.Authorizer
	objects       storage.Store
	retentionDays int
}

func New(store *repository.FilesTasks, rbac *repository.RBAC, auth *authorization.Authorizer, objects storage.Store) *Service {
	return &Service{store: store, rbac: rbac, auth: auth, objects: objects}
}

// SetAuditRetention is applied once during explicit process assembly; 0 retains all logs.
func (s *Service) SetAuditRetention(days int) { s.retentionDays = days }

// Dispatch publishes only a reserved snapshot. The terminal state and outbox
// deletion are committed together, independently of broker acknowledgements.
func (s *Service) Dispatch(ctx context.Context, publish func(context.Context, string, task.Payload) error) error {
	rows, err := s.store.PendingOutbox(ctx)
	if err != nil {
		return err
	}
	for _, o := range rows {
		reserved, err := s.store.ReserveDelivery(ctx, o)
		if err != nil {
			return err
		}
		if !reserved {
			continue
		}
		id := fmt.Sprintf("job-%d-%d-delivery-%d", o.TaskID, o.Generation, o.Delivery+1)
		if err = publish(ctx, id, task.Payload{ID: o.TaskID, Generation: o.Generation}); err != nil {
			return err
		}
		if err = s.store.Delivered(ctx, o); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Process(ctx context.Context, p task.Payload) error {
	var job *model.Task
	err := s.store.Transaction(ctx, func(tx *repository.FilesTasks) error {
		t, err := tx.Task(ctx, p.ID, true)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		now, err := tx.Now(ctx)
		if err != nil {
			return err
		}
		if t.Generation != p.Generation || t.Status == "succeeded" || t.Status == "failed" || t.NextRunAt.After(now) || (t.Status == "running" && t.LeaseUntil != nil && t.LeaseUntil.After(now)) {
			return nil
		}
		if t.Attempts >= t.MaxAttempts {
			t.Status = "failed"
			t.Error = "任务多次中断，请人工重试"
			t.UpdatedAt = now
			t.LeaseUntil = nil
			if err = tx.SaveTask(ctx, t); err != nil {
				return err
			}
			return tx.DropOutbox(ctx, t.ID)
		}
		t.Attempts++
		t.Status = "running"
		t.UpdatedAt = now
		lease := now.Add(repository.ExecutionLease)
		t.LeaseUntil = &lease
		if err = tx.SaveTask(ctx, t); err != nil {
			return err
		}
		job = t
		return tx.StartExecution(ctx, t)
	})
	if err != nil || job == nil {
		return err
	}
	if id, err := trace.TraceIDFromHex(job.TraceID); err == nil {
		ctx = trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{TraceID: id, Remote: true}))
	}
	runCtx, stop := s.keepLease(ctx, job)
	defer stop()
	var size int64
	var sum string
	switch job.Kind {
	case task.Export:
		size, sum, err = s.export(runCtx, job)
	case task.Delete:
		err = s.deleteFile(runCtx, job, job.FileID, time.Time{})
	case task.Cleanup:
		err = s.cleanup(runCtx, job)
	default:
		err = xerr.New(codes.InvalidArgument)
	}
	if err == nil {
		err = s.complete(runCtx, job, size, sum)
		if errors.Is(err, errLostLease) {
			return nil
		}
	}
	if err == nil {
		logx.WithContext(ctx).Infow("system task completed", logx.Field("taskId", job.ID), logx.Field("attempt", job.Attempts))
		return nil
	}
	logx.WithContext(ctx).Errorw("system task attempt failed", append(dbx.ErrorFields(err), logx.Field("taskId", job.ID), logx.Field("attempt", job.Attempts))...)
	// Parent may have been canceled during shutdown. A short independent write records failure;
	// if this also fails, the durable lease/outbox recovers after expiry.
	saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	return s.failed(saveCtx, job, err)
}
func (s *Service) authorized(ctx context.Context, tx *repository.RBAC, owner uint64) error {
	a, err := s.auth.Deferred(ctx, tx, owner)
	if err != nil {
		return err
	}
	if !a.Covers([]string{resources.TaskExport, resources.DictionaryRead, resources.FileRead}) {
		return xerr.New(codes.PermissionDenied)
	}
	return nil
}

// Neutralize formula prefixes before encoding cells for spreadsheet applications.
func CSVCell(v string) string {
	trim := strings.TrimLeft(v, " \t\r\n")
	if trim != "" && strings.ContainsAny(trim[:1], "=+-@") || strings.HasPrefix(v, "\t") || strings.HasPrefix(v, "\r") {
		return "'" + v
	}
	return v
}
func (s *Service) export(ctx context.Context, job *model.Task) (int64, string, error) {
	var dictionaries []model.Dictionary
	var items []model.DictionaryItem
	err := s.rbac.Transaction(ctx, false, func(tx *repository.RBAC) error {
		if err := s.authorized(ctx, tx, job.OwnerID); err != nil {
			return err
		}
		var err error
		dictionaries, items, err = tx.FilesTasks().DictionaryExport(ctx)
		return err
	})
	if err != nil {
		return 0, "", err
	}
	if len(dictionaries) > 1000 || len(items) > 10000 {
		return 0, "", xerr.New(codes.ResourceExhausted)
	}
	var data bytes.Buffer
	data.WriteString("\xef\xbb\xbf")
	w := csv.NewWriter(&data)
	w.Write([]string{"字典标识", "字典名称", "字典状态", "字典项值", "字典项标签", "排序", "字典项状态"})
	groups := map[uint64][]model.DictionaryItem{}
	for _, i := range items {
		groups[i.DictionaryID] = append(groups[i.DictionaryID], i)
	}
	for _, d := range dictionaries {
		children := groups[d.ID]
		if len(children) == 0 {
			children = []model.DictionaryItem{{}}
		}
		for _, i := range children {
			w.Write([]string{CSVCell(d.Code), CSVCell(d.Name), strconv.FormatBool(d.Enabled), CSVCell(i.Value), CSVCell(i.Label), strconv.FormatInt(i.Sort, 10), strconv.FormatBool(i.Enabled)})
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		return 0, "", err
	}
	if data.Len() > int(storage.MaxSize) {
		return 0, "", xerr.New(codes.ResourceExhausted)
	}
	f, err := s.store.File(ctx, job.FileID)
	if err != nil {
		return 0, "", err
	}
	if f.Status != "pending" {
		return 0, "", xerr.New(codes.FailedPrecondition)
	}
	if err = s.checkOwner(ctx, job); err != nil {
		return 0, "", err
	}
	err = s.objects.Put(ctx, f.ObjectKey, bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil && !errors.Is(err, storage.ErrExists) {
		return 0, "", err
	}
	// A crashed attempt may already have written this immutable result; resume the same export.
	r, err := s.objects.Open(ctx, f.ObjectKey)
	if err != nil {
		return 0, "", err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, storage.MaxSize+1))
	if err != nil {
		return 0, "", err
	}
	if n > storage.MaxSize {
		return 0, "", xerr.New(codes.ResourceExhausted)
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}
func (s *Service) complete(ctx context.Context, job *model.Task, size int64, sum string) error {
	return s.rbac.Transaction(ctx, true, func(tx *repository.RBAC) error {
		r := tx.FilesTasks()
		current, err := r.Task(ctx, job.ID, true)
		if err != nil {
			return err
		}
		now, err := r.Now(ctx)
		if err != nil {
			return err
		}
		if !sameAttempt(current, job, now) {
			return errLostLease
		}
		if job.Kind == task.Export {
			if err = s.authorized(ctx, tx, job.OwnerID); err != nil {
				return err
			}
			f, err := r.File(ctx, job.FileID)
			if err != nil {
				return err
			}
			if f.Status != "pending" {
				return xerr.New(codes.FailedPrecondition)
			}
			f.Status, f.Size, f.SHA256, f.UpdatedAt = "ready", size, sum, now
			if err = r.SaveFile(ctx, f); err != nil {
				return err
			}
		}
		current.Status = "succeeded"
		current.Error = ""
		current.LeaseUntil = nil
		current.UpdatedAt = now
		if err = r.SaveTask(ctx, current); err != nil {
			return err
		}
		return r.DropOutbox(ctx, current.ID)
	})
}
func sameAttempt(a, b *model.Task, now time.Time) bool {
	return a.LeaseUntil != nil && a.LeaseUntil.After(now) && a.Generation == b.Generation && a.Attempts == b.Attempts && a.Status == "running"
}
func (s *Service) failed(ctx context.Context, job *model.Task, cause error) error {
	return s.store.Transaction(ctx, func(tx *repository.FilesTasks) error {
		current, err := tx.Task(ctx, job.ID, true)
		if err != nil {
			return err
		}
		now, err := tx.Now(ctx)
		if err != nil {
			return err
		}
		if !sameAttempt(current, job, now) {
			return nil
		}
		permanent := false
		message := "存储或依赖暂时不可用，将自动重试"
		switch status.Code(cause) {
		case codes.PermissionDenied:
			permanent = true
			message = "发起人的账号或导出权限已失效"
		case codes.ResourceExhausted:
			permanent = true
			message = "导出超过 1000 个字典、10000 个字典项或 10 MiB 限制"
		case codes.InvalidArgument, codes.FailedPrecondition, codes.NotFound:
			permanent = true
			message = "任务参数或关联文件状态无效"
		}
		if errors.Is(cause, errPartialCleanup) {
			permanent = true
			message = "部分文件清理失败或尚未完成，后续清理计划会继续处理"
		}
		current.Status = "pending"
		current.Error = message
		current.LeaseUntil = nil
		current.UpdatedAt = now
		current.NextRunAt = current.UpdatedAt.Add(time.Duration(1<<min(current.Attempts, 6)) * time.Second)
		if errors.Is(cause, errDeletionBusy) {
			current.NextRunAt = now.Add(repository.ExecutionLease)
			current.Error = "文件已被其他任务领取，将在租约到期后重试"
		}
		if permanent || current.Attempts >= current.MaxAttempts {
			current.Status = "failed"
			if !permanent {
				current.Error = "多次重试后依赖仍不可用，请检查服务后重试"
			}
		}
		if err = tx.SaveTask(ctx, current); err != nil {
			return err
		}
		if current.Status == "failed" {
			return tx.DropOutbox(ctx, current.ID)
		}
		return tx.PutOutbox(ctx, current)
	})
}
