package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

const backgroundEnv = "MINING_AGENT_BACKGROUND_CHILD"

type launchResult struct {
	Summary string
	Error   string
}

func launchBackground() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Env = append(os.Environ(), backgroundEnv+"=1")
	detach(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch background agent: %w", err)
	}
	var result launchResult
	err = json.NewDecoder(io.LimitReader(pipe, 65536)).Decode(&result)
	if err != nil || result.Error != "" {
		_ = cmd.Wait()
		if err != nil {
			return fmt.Errorf("background startup failed before confirmation: %w", err)
		}
		return errors.New(result.Error)
	}
	_ = pipe.Close()
	_ = cmd.Process.Release()
	fmt.Print(result.Summary)
	fmt.Println("Running in the background. Use ./mine status or ./mine stop.")
	return nil
}
