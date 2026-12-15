package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

type bridgeClient struct {
	command *exec.Cmd
	input   io.WriteCloser
	output  *bufio.Reader
}

func startBridge(ctx context.Context, path, address string) (*bridgeClient, error) {
	command := exec.CommandContext(ctx, "python3", "-u", path, address)
	input, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	command.Stderr = os.Stderr
	if err = command.Start(); err != nil {
		input.Close()
		return nil, err
	}
	client := &bridgeClient{command, input, bufio.NewReader(output)}
	if err = client.ack(); err != nil {
		client.close()
		return nil, err
	}
	return client, nil
}
func (client *bridgeClient) ack() error {
	result := make(chan error, 1)
	go func() {
		response, err := client.output.ReadString('\n')
		if err == nil && response != "OK\n" {
			err = fmt.Errorf("bridge: %s", response)
		}
		result <- err
	}()
	select {
	case err := <-result:
		return err
	case <-time.After(45 * time.Second):
		client.command.Process.Kill()
		<-result
		return fmt.Errorf("bridge timeout")
	}
}
func (client *bridgeClient) send(data []byte) error {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := client.input.Write(header[:]); err != nil {
		return err
	}
	if _, err := client.input.Write(data); err != nil {
		return err
	}
	return client.ack()
}
func (client *bridgeClient) close() {
	client.input.Close()
	done := make(chan struct{})
	go func() { client.command.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		client.command.Process.Kill()
		<-done
	}
}
