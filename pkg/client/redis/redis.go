package redis

import (
	"fmt"
	"time"

	redigo "github.com/gomodule/redigo/redis"
	"github.com/spf13/viper"

	"github.com/nimbolus/terraform-backend/internal"
)

func NewPool() (*redigo.Pool, error) {
	viper.SetDefault("redis_addr", "localhost:6379")

	pass, err := internal.SecretEnvOrFile("redis_password", "redis_password_file")
	if err != nil {
		return nil, fmt.Errorf("getting redis password: %w", err)
	}

	return &redigo.Pool{
		MaxIdle:     3,
		IdleTimeout: 240 * time.Second,
		Dial: func() (redigo.Conn, error) {
			return redigo.Dial("tcp", viper.GetString("redis_addr"), redigo.DialPassword(pass))
		},
		TestOnBorrow: func(c redigo.Conn, t time.Time) error {
			_, err := c.Do("PING")

			return err
		},
	}, nil
}
