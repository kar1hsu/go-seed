// Package taskx owns the RabbitMQ transport. Business payloads belong to each domain.
package taskx

import (
	"errors"
	"net"
	"regexp"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Config struct {
	Addr     string
	User     string
	Password string
	Vhost    string
	TLS      bool
	Name     string
}

func (c Config) Validate() error {
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil || host == "" || port == "" || c.User == "" || c.Password == "" || c.Vhost == "" || !regexp.MustCompile(`^goseed_[a-z0-9_]{1,100}_system$`).MatchString(c.Name) {
		return errors.New("invalid RabbitMQ configuration")
	}
	return nil
}

func (c Config) Dial() (*amqp.Connection, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	scheme := "amqp://"
	if c.TLS {
		scheme = "amqps://"
	}
	return amqp.DialConfig(scheme+c.Addr, amqp.Config{
		Vhost: c.Vhost, SASL: []amqp.Authentication{&amqp.PlainAuth{Username: c.User, Password: c.Password}},
		Heartbeat: 5 * time.Second, Dial: amqp.DefaultDial(4 * time.Second),
	})
}
