//go:build linux

package secret

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// NewPlatformStore returns the Linux freedesktop.org Secret Service store
// using the existing local Unix session bus only.
func NewPlatformStore() Store {
	return newSecretServiceStore(os.Getenv, dialLinuxSecretService)
}

func dialLinuxSecretService(ctx context.Context, addr string) (ssClient, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var lastErr error
	for _, entry := range strings.Split(addr, ";") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		socketAddr, err := parseUnixSocketAddr(strings.TrimSpace(entry))
		if err != nil {
			lastErr = err
			continue
		}
		var d net.Dialer
		nc, err := d.DialContext(ctx, "unix", socketAddr)
		if err != nil {
			lastErr = wrapDBusError(err)
			continue
		}
		unixConn, ok := nc.(*net.UnixConn)
		if !ok {
			_ = nc.Close()
			lastErr = &ssRPCError{Transport: true, Message: "unexpected non-unix D-Bus connection"}
			continue
		}
		conn, err := dbus.DialUnix(unixConn)
		if err != nil {
			_ = unixConn.Close()
			lastErr = wrapDBusError(err)
			continue
		}
		// Tie ctx cancellation only to the initial Auth/Hello handshake so later
		// best-effort Dismiss/CloseSession calls can still run after ctx cancels.
		stopCancel := context.AfterFunc(ctx, func() {
			_ = unixConn.Close()
		})
		if err := conn.Auth(nil); err != nil {
			stopCancel()
			_ = conn.Close()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			lastErr = wrapDBusError(err)
			continue
		}
		if err := conn.Hello(); err != nil {
			stopCancel()
			_ = conn.Close()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			lastErr = wrapDBusError(err)
			continue
		}
		if !stopCancel() {
			_ = conn.Close()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			return nil, &ssRPCError{Transport: true, Message: "D-Bus connection closed during handshake"}
		}
		return &dbusSSClient{conn: conn}, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, &ssRPCError{Transport: true, Message: "no valid unix D-Bus socket endpoint"}
}

func parseUnixSocketAddr(entry string) (string, error) {
	transport, rest, ok := strings.Cut(entry, ":")
	if !ok || transport != "unix" {
		return "", &ssRPCError{Message: "unsupported non-local D-Bus transport"}
	}
	var pathVal, abstractVal string
	for _, pair := range strings.Split(rest, ",") {
		if pair == "" {
			continue
		}
		k, v, ok := strings.Cut(pair, "=")
		if !ok || v == "" {
			continue
		}
		switch k {
		case "path":
			pathVal = v
		case "abstract":
			abstractVal = v
		}
	}
	switch {
	case pathVal != "" && abstractVal == "":
		return pathVal, nil
	case abstractVal != "" && pathVal == "":
		return "@" + abstractVal, nil
	default:
		return "", &ssRPCError{Message: "invalid unix D-Bus socket endpoint"}
	}
}

type dbusSSClient struct {
	conn *dbus.Conn
}

type dbusSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

func wrapDBusError(err error) error {
	if err == nil {
		return nil
	}
	var de dbus.Error
	if errors.As(err, &de) {
		return &ssRPCError{
			Name:       de.Name,
			Message:    de.Error(),
			Underlying: err,
		}
	}
	return &ssRPCError{
		Transport:  true,
		Message:    err.Error(),
		Underlying: err,
	}
}

func (c *dbusSSClient) GetNameOwner(ctx context.Context, name string) (string, error) {
	var owner string
	err := c.conn.Object(ssDBusName, ssDBusPath).
		CallWithContext(ctx, ssDBusName+".GetNameOwner", 0, name).
		Store(&owner)
	return owner, wrapDBusError(err)
}

func (c *dbusSSClient) SubscribeOwnerChange(ctx context.Context, name string) (ssOwnerSub, error) {
	opts := []dbus.MatchOption{
		dbus.WithMatchSender(ssDBusName),
		dbus.WithMatchObjectPath(ssDBusPath),
		dbus.WithMatchInterface(ssDBusName),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, name),
	}
	ch := make(chan *dbus.Signal, 8)
	c.conn.Signal(ch)
	if err := c.conn.AddMatchSignalContext(ctx, opts...); err != nil {
		c.conn.RemoveSignal(ch)
		return nil, wrapDBusError(err)
	}
	out := make(chan ssOwnerChange, 8)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(out)
		for {
			select {
			case <-stop:
				return
			case sig, ok := <-ch:
				if !ok {
					return
				}
				if sig.Name != ssDBusName+".NameOwnerChanged" || len(sig.Body) < 3 {
					continue
				}
				n, ok1 := sig.Body[0].(string)
				oldO, ok2 := sig.Body[1].(string)
				newO, ok3 := sig.Body[2].(string)
				if !ok1 || !ok2 || !ok3 || n != name {
					continue
				}
				select {
				case out <- ssOwnerChange{Name: n, OldOwner: oldO, NewOwner: newO}:
				case <-stop:
					return
				}
			}
		}
	}()
	return &dbusOwnerSub{conn: c.conn, opts: opts, raw: ch, out: out, stop: stop, wg: &wg}, nil
}

type dbusOwnerSub struct {
	conn *dbus.Conn
	opts []dbus.MatchOption
	raw  chan *dbus.Signal
	out  chan ssOwnerChange
	stop chan struct{}
	once sync.Once
	wg   *sync.WaitGroup
}

func (s *dbusOwnerSub) Events() <-chan ssOwnerChange { return s.out }

func (s *dbusOwnerSub) Close(ctx context.Context) {
	s.once.Do(func() {
		s.conn.RemoveSignal(s.raw)
		_ = s.conn.RemoveMatchSignalContext(ctx, s.opts...)
		close(s.stop)
		s.wg.Wait()
	})
}

func (c *dbusSSClient) OpenPlainSession(ctx context.Context) (string, error) {
	var out dbus.Variant
	var sessionPath dbus.ObjectPath
	err := c.conn.Object(ssBusName, ssServicePath).
		CallWithContext(ctx, ssServiceIface+".OpenSession", 0, "plain", dbus.MakeVariant("")).
		Store(&out, &sessionPath)
	return string(sessionPath), wrapDBusError(err)
}

func (c *dbusSSClient) CloseSession(ctx context.Context, sessionPath string) error {
	err := c.conn.Object(ssBusName, dbus.ObjectPath(sessionPath)).
		CallWithContext(ctx, ssSessionIface+".Close", 0).
		Store()
	return wrapDBusError(err)
}

func (c *dbusSSClient) ReadAlias(ctx context.Context, alias string) (string, error) {
	var colPath dbus.ObjectPath
	err := c.conn.Object(ssBusName, ssServicePath).
		CallWithContext(ctx, ssServiceIface+".ReadAlias", 0, alias).
		Store(&colPath)
	return string(colPath), wrapDBusError(err)
}

func (c *dbusSSClient) GetBoolProperty(ctx context.Context, path, iface, prop string) (bool, error) {
	var v dbus.Variant
	err := c.conn.Object(ssBusName, dbus.ObjectPath(path)).
		CallWithContext(ctx, ssPropsIface+".Get", 0, iface, prop).
		Store(&v)
	if err != nil {
		return false, wrapDBusError(err)
	}
	b, ok := v.Value().(bool)
	if !ok {
		return false, &ssRPCError{Message: "unexpected non-boolean D-Bus property"}
	}
	return b, nil
}

func (c *dbusSSClient) SearchItems(ctx context.Context, attrs map[string]string) ([]string, []string, error) {
	var unlocked, locked []dbus.ObjectPath
	err := c.conn.Object(ssBusName, ssServicePath).
		CallWithContext(ctx, ssServiceIface+".SearchItems", 0, attrs).
		Store(&unlocked, &locked)
	if err != nil {
		return nil, nil, wrapDBusError(err)
	}
	return objPathsToStrings(unlocked), objPathsToStrings(locked), nil
}

func (c *dbusSSClient) Unlock(ctx context.Context, paths []string) ([]string, string, error) {
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	err := c.conn.Object(ssBusName, ssServicePath).
		CallWithContext(ctx, ssServiceIface+".Unlock", 0, stringsToObjPaths(paths)).
		Store(&unlocked, &prompt)
	if err != nil {
		return nil, "", wrapDBusError(err)
	}
	return objPathsToStrings(unlocked), string(prompt), nil
}

func (c *dbusSSClient) CreateItem(ctx context.Context, collectionPath, label string, attrs map[string]string, sec ssSecret) (string, string, error) {
	props := map[string]dbus.Variant{
		ssItemIface + ".Label":      dbus.MakeVariant(label),
		ssItemIface + ".Attributes": dbus.MakeVariant(attrs),
	}
	ds := dbusSecret{
		Session:     dbus.ObjectPath(sec.Session),
		Parameters:  sec.Parameters,
		Value:       sec.Value,
		ContentType: sec.ContentType,
	}
	var item, prompt dbus.ObjectPath
	// replace=false ensures existing entries are never overwritten.
	err := c.conn.Object(ssBusName, dbus.ObjectPath(collectionPath)).
		CallWithContext(ctx, ssCollectionIface+".CreateItem", 0, props, ds, false).
		Store(&item, &prompt)
	return string(item), string(prompt), wrapDBusError(err)
}

func (c *dbusSSClient) GetSecret(ctx context.Context, itemPath, sessionPath string) (ssSecret, error) {
	var ds dbusSecret
	err := c.conn.Object(ssBusName, dbus.ObjectPath(itemPath)).
		CallWithContext(ctx, ssItemIface+".GetSecret", 0, dbus.ObjectPath(sessionPath)).
		Store(&ds)
	if err != nil {
		return ssSecret{}, wrapDBusError(err)
	}
	return ssSecret{
		Session:     string(ds.Session),
		Parameters:  ds.Parameters,
		Value:       ds.Value,
		ContentType: ds.ContentType,
	}, nil
}

func (c *dbusSSClient) DeleteItem(ctx context.Context, itemPath string) (string, error) {
	var prompt dbus.ObjectPath
	err := c.conn.Object(ssBusName, dbus.ObjectPath(itemPath)).
		CallWithContext(ctx, ssItemIface+".Delete", 0).
		Store(&prompt)
	return string(prompt), wrapDBusError(err)
}

func (c *dbusSSClient) SubscribePrompt(ctx context.Context, sender, promptPath string) (ssPromptSub, error) {
	opts := []dbus.MatchOption{
		dbus.WithMatchSender(sender),
		dbus.WithMatchObjectPath(dbus.ObjectPath(promptPath)),
		dbus.WithMatchInterface(ssPromptIface),
		dbus.WithMatchMember("Completed"),
	}
	ch := make(chan *dbus.Signal, 4)
	c.conn.Signal(ch)
	if err := c.conn.AddMatchSignalContext(ctx, opts...); err != nil {
		c.conn.RemoveSignal(ch)
		return nil, wrapDBusError(err)
	}
	out := make(chan ssPromptEvent, 4)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(out)
		for {
			select {
			case <-stop:
				return
			case sig, ok := <-ch:
				if !ok {
					return
				}
				if sig.Name != ssPromptIface+".Completed" || len(sig.Body) < 2 {
					continue
				}
				dismissed, ok := sig.Body[0].(bool)
				if !ok {
					continue
				}
				var result any
				if v, ok := sig.Body[1].(dbus.Variant); ok {
					switch rv := v.Value().(type) {
					case dbus.ObjectPath:
						result = string(rv)
					case []dbus.ObjectPath:
						result = objPathsToStrings(rv)
					default:
						result = rv
					}
				}
				ev := ssPromptEvent{
					Sender:    sig.Sender,
					Path:      string(sig.Path),
					Dismissed: dismissed,
					Result:    result,
				}
				select {
				case out <- ev:
				case <-stop:
					return
				}
			}
		}
	}()
	return &dbusPromptSub{conn: c.conn, opts: opts, raw: ch, out: out, stop: stop, wg: &wg}, nil
}

type dbusPromptSub struct {
	conn *dbus.Conn
	opts []dbus.MatchOption
	raw  chan *dbus.Signal
	out  chan ssPromptEvent
	stop chan struct{}
	once sync.Once
	wg   *sync.WaitGroup
}

func (s *dbusPromptSub) Events() <-chan ssPromptEvent { return s.out }

func (s *dbusPromptSub) Close(ctx context.Context) {
	s.once.Do(func() {
		s.conn.RemoveSignal(s.raw)
		_ = s.conn.RemoveMatchSignalContext(ctx, s.opts...)
		close(s.stop)
		s.wg.Wait()
	})
}

func (c *dbusSSClient) CallPrompt(ctx context.Context, promptPath string) error {
	err := c.conn.Object(ssBusName, dbus.ObjectPath(promptPath)).
		CallWithContext(ctx, ssPromptIface+".Prompt", 0, "").
		Store()
	return wrapDBusError(err)
}

func (c *dbusSSClient) CallDismiss(ctx context.Context, promptPath string) error {
	err := c.conn.Object(ssBusName, dbus.ObjectPath(promptPath)).
		CallWithContext(ctx, ssPromptIface+".Dismiss", 0).
		Store()
	return wrapDBusError(err)
}

func (c *dbusSSClient) Disconnected() <-chan struct{} {
	return c.conn.Context().Done()
}

func (c *dbusSSClient) Close() error {
	return c.conn.Close()
}

func objPathsToStrings(in []dbus.ObjectPath) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = string(p)
	}
	return out
}

func stringsToObjPaths(in []string) []dbus.ObjectPath {
	out := make([]dbus.ObjectPath, len(in))
	for i, p := range in {
		out[i] = dbus.ObjectPath(p)
	}
	return out
}
