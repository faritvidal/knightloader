package gofile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/dop251/goja"
)

// scriptMaxAge is how long a copy of the website's signing script is used.
// Gofile rotates the secret in it and stops taking a retired one six hours
// after a rotation, banning the address that sends it, so a copy is fetched
// again well before that.
var scriptMaxAge = time.Hour

// scriptTimeout bounds one run of the script, which comes from the network
// and so could loop.
var scriptTimeout = 5 * time.Second

// maxCallStack bounds the script's calls into each other, which otherwise grow
// until the process is out of memory.
const maxCallStack = 512

// maxScript caps how much of the script is read. Gofile's is about 40 KB.
const maxScript = 1 << 20

// language is what the website sends as the browser's language, in the
// signature and beside it.
const language = "en-US"

// signer runs Gofile's own signing script, /js/wt.obf.js, the way the website
// does. Its secret changes, so it is not copied here.
type signer struct {
	vm      *goja.Runtime
	sign    goja.Callable
	fetched time.Time
}

// websiteToken is the X-Website-Token the website sends with a request made
// with token.
func (c *Client) websiteToken(ctx context.Context, token string) (string, error) {
	c.signMu.Lock()
	defer c.signMu.Unlock()
	if c.signer == nil || c.now().Sub(c.signer.fetched) > scriptMaxAge {
		s, err := c.loadSigner(ctx)
		if err != nil {
			return "", err
		}
		c.signer = s
	}
	s := c.signer
	var signature string
	err := s.run(func() error {
		v, err := s.sign(goja.Undefined(), s.vm.ToValue(token))
		if err != nil {
			return err
		}
		// Only a plain string, as writing out an object runs its toString.
		var ok bool
		if signature, ok = v.Export().(string); !ok {
			return errors.New("generateWT returned no text")
		}
		return nil
	})
	if err != nil {
		c.signer = nil
		return "", fmt.Errorf("gofile: the website's signing script failed: %w", err)
	}
	return signature, nil
}

// run calls do, which may run the script, for no longer than scriptTimeout. A
// getter of the script that throws comes out of goja as a panic.
func (s *signer) run(do func() error) (err error) {
	timer := time.AfterFunc(scriptTimeout, func() { s.vm.Interrupt("it ran too long") })
	defer func() {
		timer.Stop()
		s.vm.ClearInterrupt()
		if recover() != nil {
			err = errors.New("it threw an error")
		}
	}()
	return do()
}

func (c *Client) loadSigner(ctx context.Context) (*signer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/js/wt.obf.js", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gofile: the website's signing script answered %d", resp.StatusCode)
	}
	src, err := io.ReadAll(io.LimitReader(resp.Body, maxScript))
	if err != nil {
		return nil, err
	}

	vm := goja.New()
	nav := vm.NewObject()
	nav.Set("userAgent", c.ua)
	nav.Set("language", language)
	vm.Set("navigator", nav)
	vm.Set("window", vm.GlobalObject())
	vm.SetMaxCallStackSize(maxCallStack)
	s := &signer{vm: vm, fetched: c.now()}
	err = s.run(func() error {
		if _, err := vm.RunString(string(src)); err != nil {
			return err
		}
		var ok bool
		if s.sign, ok = goja.AssertFunction(vm.Get("generateWT")); !ok {
			return errors.New("it has no generateWT")
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("gofile: the website's signing script does not run: %w", err)
	}
	return s, nil
}
