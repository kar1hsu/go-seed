package svc

import (
	"context"
	"errors"
	"testing"

	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/kar1hsu/go-seed/services/system/rpc/system"
	"google.golang.org/grpc"
)

type rateClient struct {
	system.System
	reply *pb.GetMemberRateLimitsResponse
	err   error
}

func (c *rateClient) GetMemberRateLimits(context.Context, *pb.GetMemberRateLimitsRequest, ...grpc.CallOption) (*pb.GetMemberRateLimitsResponse, error) {
	return c.reply, c.err
}

func TestMemberRatesRejectMalformedOrUnavailablePolicy(t *testing.T) {
	client := &rateClient{reply: &pb.GetMemberRateLimitsResponse{LoginPerMinute: 27, RegisterPerMinute: 5}}
	login, register, err := memberRates(t.Context(), client)
	if err != nil || login != 27 || register != 5 {
		t.Fatal(login, register, err)
	}
	for _, invalid := range []*pb.GetMemberRateLimitsResponse{
		nil, {LoginPerMinute: 5}, {RegisterPerMinute: 5},
		{LoginPerMinute: 10001, RegisterPerMinute: 1},
		{LoginPerMinute: 1, RegisterPerMinute: -1},
	} {
		client.reply = invalid
		if _, _, err := memberRates(t.Context(), client); err == nil {
			t.Fatalf("invalid reply accepted: %v", invalid)
		}
	}
	client.err = errors.New("system unavailable")
	if _, _, err := memberRates(t.Context(), client); !errors.Is(err, client.err) {
		t.Fatal("lost dependency failure")
	}
}
