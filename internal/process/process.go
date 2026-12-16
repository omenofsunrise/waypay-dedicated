package process

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Child struct {
	cmd   *exec.Cmd
	input io.WriteCloser
	done  chan struct{}
	URL   string
}

func (c *Child) Done() <-chan struct{} { return c.done }

func (c *Child) Stop() {
	c.input.Close()
	select {
	case <-c.done:
	case <-time.After(12 * time.Second):
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}

func Start(ctx context.Context, cmd *exec.Cmd) (*Child, error) {
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		input.Close()
		reader.Close()
		writer.Close()
		return nil, err
	}
	writer.Close()
	c := &Child{cmd: cmd, input: input, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(c.done)
	}()
	address := make(chan string, 1)
	go func() {
		defer reader.Close()
		output := bufio.NewReaderSize(reader, 2048)
		line, err := output.ReadSlice('\n')
		if err != nil {
			address <- ""
			return
		}
		address <- string(line[:len(line)-1])
		_, _ = io.Copy(io.Discard, output)
	}()
	select {
	case <-ctx.Done():
		c.Stop()
		return nil, ctx.Err()
	case addr := <-address:
		if addr == "" || strings.HasPrefix(addr, "error: ") {
			c.Stop()
			if addr == "" {
				return nil, errors.New("process exited before announcing readiness")
			}
			return nil, errors.New(strings.TrimPrefix(addr, "error: "))
		}
		host, port, err := net.SplitHostPort(addr)
		n, parseErr := strconv.ParseUint(port, 10, 16)
		if err != nil || host != "127.0.0.1" || parseErr != nil || n == 0 {
			c.Stop()
			return nil, errors.New("expected a loopback address on process stdout")
		}
		c.URL = "http://" + addr
		return c, nil
	}
}
