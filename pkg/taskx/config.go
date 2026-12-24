// Package taskx connects task processes to domain registrations and the queue.
package taskx

import (
	"fmt"
	"regexp"

	"github.com/hibiken/asynq"
)

type Config struct {
	Addr     string
	Password string `json:",optional"`
	DB       int    `json:",default=1"`
	Name     string
}

func (c Config) Validate() error {
	if c.Addr == "" || c.DB < 0 || !regexp.MustCompile(`^[a-z][a-z0-9_-]{0,113}$`).MatchString(c.Name) {
		return fmt.Errorf("invalid queue configuration")
	}
	return nil
}
func (c Config) Redis() asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: c.Addr, Password: c.Password, DB: c.DB}
}
