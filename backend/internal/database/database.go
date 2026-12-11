package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/fxamacker/cbor/v2"
	gorilla "github.com/gorilla/websocket"

	surrealgoorm "github.com/kemboi22/surreal-go-orm"
	"github.com/kemboi22/surreal-go-orm/migrator"
	"github.com/surrealdb/surrealdb.go"
	"github.com/surrealdb/surrealdb.go/contrib/rews"
	"github.com/surrealdb/surrealdb.go/pkg/connection"
	"github.com/surrealdb/surrealdb.go/pkg/connection/gorillaws"
	surrealhttp "github.com/surrealdb/surrealdb.go/pkg/connection/http"
	sdklogger "github.com/surrealdb/surrealdb.go/pkg/logger"
	"github.com/xmtrxi/edms/internal/config"
)

// httpResignInterval is how often an HTTP client signs in again. SurrealDB
// system-user tokens last 1h by default, and over HTTP every request carries
// the token, so it must be replaced before it expires.
const httpResignInterval = 30 * time.Minute

type DB struct {
	client *surrealdb.DB
	stop   chan struct{}
	once   sync.Once
}

func Connect(ctx context.Context, cfg config.DatabaseConfig) (*DB, error) {
	if cfg.URL == "" {
		return nil, errors.New("surrealdb url is required")
	}

	u, err := url.ParseRequestURI(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse surrealdb url: %w", err)
	}

	client, err := open(ctx, u, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to surrealdb: %w", err)
	}

	db := &DB{client: client, stop: make(chan struct{})}

	if err := client.Use(ctx, cfg.Namespace, cfg.Database); err != nil {
		_ = client.Close(ctx)
		return nil, fmt.Errorf("select surrealdb namespace/database: %w", err)
	}

	// WebSocket connections sign in inside their own Connect (see authedWS);
	// HTTP connections sign in here and refresh the token periodically.
	if (u.Scheme == "http" || u.Scheme == "https") && hasCredentials(cfg) {
		if _, err := client.SignIn(ctx, credentials(cfg)); err != nil {
			_ = client.Close(ctx)
			return nil, fmt.Errorf("sign in to surrealdb: %w", err)
		}
		go db.resignLoop(cfg)
	}

	return db, nil
}

func hasCredentials(cfg config.DatabaseConfig) bool {
	return cfg.User != "" || cfg.Password != ""
}

func credentials(cfg config.DatabaseConfig) surrealdb.Auth {
	return surrealdb.Auth{Username: cfg.User, Password: cfg.Password}
}

// resignLoop keeps an HTTP client's token fresh.
func (db *DB) resignLoop(cfg config.DatabaseConfig) {
	t := time.NewTicker(httpResignInterval)
	defer t.Stop()
	for {
		select {
		case <-db.stop:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if _, err := db.client.SignIn(ctx, credentials(cfg)); err != nil {
				slog.Error("surrealdb: refresh sign-in failed", "error", err)
			}
			cancel()
		}
	}
}

// open mirrors surrealdb.FromEndpointURLString but wraps the request
// marshaler so datetimes are sent in the form every server version accepts.
// WebSocket connections reconnect on their own and sign in again with the
// configured credentials, so a dropped socket or an expired token does not
// leave the client dead.
func open(ctx context.Context, u *url.URL, cfg config.DatabaseConfig) (*surrealdb.DB, error) {
	conf := connection.NewConfig(u)
	conf.Marshaler = datetimeMarshaler{inner: conf.Marshaler}
	if err := conf.Validate(); err != nil {
		return nil, fmt.Errorf("invalid connection config: %w", err)
	}

	switch u.Scheme {
	case "http", "https":
		return surrealdb.FromConnection(ctx, surrealhttp.New(conf))
	case "ws", "wss":
		rc := rews.New(func(context.Context) (*authedWS, error) {
			return &authedWS{Connection: gorillaws.New(conf), cfg: cfg}, nil
		}, 5*time.Second, conf.Unmarshaler, sdklogger.New(slog.Default().Handler()))
		client, err := surrealdb.FromConnection(ctx, rc)
		if err != nil {
			return nil, err
		}
		// Retry only reconnects: a bad URL or password should fail startup
		// at once instead of sitting in backoff.
		rc.Retryer = rews.NewExponentialBackoffRetryer()
		return client, nil
	default:
		return nil, fmt.Errorf("unsupported surrealdb url scheme %q", u.Scheme)
	}
}

// wsPingInterval is how often an idle WebSocket is pinged. The ping keeps
// proxies and load balancers from dropping the socket as idle, and finds a
// dead socket before a real query does.
const wsPingInterval = 30 * time.Second

// authedWS is a WebSocket connection that signs in with the configured
// credentials as soon as it connects. rews would otherwise restore a dropped
// session with the last token, which fails once that token (1h by default)
// has expired.
//
// It also works around gorillaws v1.6.0 never reporting IsClosed after an
// abnormal close (its read loop blocks forever), which would stop rews from
// ever reconnecting: a failed send or ping marks the connection dead.
type authedWS struct {
	*gorillaws.Connection
	cfg  config.DatabaseConfig
	dead atomic.Bool
	stop chan struct{}
	once sync.Once
}

func (c *authedWS) Connect(ctx context.Context) error {
	if err := c.Connection.Connect(ctx); err != nil {
		return err
	}
	if hasCredentials(c.cfg) {
		if _, err := c.Connection.SignIn(ctx, credentials(c.cfg)); err != nil {
			_ = c.Connection.Close(ctx)
			return fmt.Errorf("sign in to surrealdb: %w", err)
		}
	}
	if err := c.Connection.Use(ctx, c.cfg.Namespace, c.cfg.Database); err != nil {
		_ = c.Connection.Close(ctx)
		return fmt.Errorf("select surrealdb namespace/database: %w", err)
	}
	c.stop = make(chan struct{})
	go c.pingLoop()
	return nil
}

func (c *authedWS) pingLoop() {
	t := time.NewTicker(wsPingInterval)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_, err := c.Connection.Send(ctx, "ping")
			cancel()
			if err != nil {
				slog.Warn("surrealdb: websocket ping failed, reconnecting", "error", err)
				c.markDead()
				return
			}
		}
	}
}

func (c *authedWS) markDead() {
	c.dead.Store(true)
	c.once.Do(func() {
		if c.stop != nil {
			close(c.stop)
		}
		// Unblocks the read loop when the socket is still half-open.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = c.Connection.Close(ctx)
		}()
	})
}

func (c *authedWS) IsClosed() bool {
	return c.dead.Load() || c.Connection.IsClosed()
}

func (c *authedWS) Send(ctx context.Context, method string, params ...any) (*connection.RPCResponse[cbor.RawMessage], error) {
	return c.Call(ctx, &connection.RPCRequest{Method: method, Params: params})
}

func (c *authedWS) Call(ctx context.Context, req *connection.RPCRequest) (*connection.RPCResponse[cbor.RawMessage], error) {
	res, err := c.Connection.Call(ctx, req)
	if err != nil && isConnError(err) {
		c.markDead()
	}
	return res, err
}

func (c *authedWS) Close(ctx context.Context) error {
	c.once.Do(func() {
		if c.stop != nil {
			close(c.stop)
		}
	})
	return c.Connection.Close(ctx)
}

// isConnError reports whether err means the socket itself is broken, as
// opposed to a query or authentication error returned by the server.
func isConnError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, gorilla.ErrCloseSent) ||
		err.Error() == "connection is closed"
}

func (db *DB) Close(ctx context.Context) error {
	if db == nil || db.client == nil {
		return nil
	}
	db.once.Do(func() { close(db.stop) })

	return db.client.Close(ctx)
}

func (db *DB) Client() *surrealdb.DB {
	if db == nil {
		return nil
	}
	return db.client
}

func (db *DB) Health(ctx context.Context) error {
	_, err := surrealdb.Query[any](ctx, db.client, "RETURN 1;", nil)
	return err
}

func AutoMigrate(ctx context.Context, db *DB, migrations []surrealgoorm.Migration) error {
	return migrator.NewAutoMigrator(db.client).AutoMigrate(ctx, migrations)
}
