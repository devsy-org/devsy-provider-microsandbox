package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdkplugin "github.com/devsy-org/devsy-runtime-sdk/plugin"
	"github.com/devsy-org/devsy-runtime-sdk/runtimev1"
	hplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	fixtureEnv   = "DEVSY_MSB_ENTRYPOINT_FIXTURE"
	imageCommand = "image"
)

var executable string

const (
	errorLevel = "error"
	infoLevel  = "info"
	warnLevel  = "warn"
	debugOn    = "true"
	unsetEnv   = "<unset>"
)

func TestMain(m *testing.M) {
	if os.Getenv("DEVSY_MSB_STARTUP_FIXTURE") == "1" {
		if _, err := startupDriver(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv(fixtureEnv) == "1" {
		os.Exit(msbFixture(os.Args[1:]))
	}
	dir, err := os.MkdirTemp("", "microsandbox-entrypoint-")
	if err != nil {
		panic(err)
	}
	executable = filepath.Join(dir, "runtime.exe")
	// #nosec G204 -- build a fixed local package to a private test directory
	cmd := exec.Command(
		"go",
		"build",
		"-race",
		"-ldflags",
		"-X main.version=test",
		"-o",
		executable,
		".",
	)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type entrypointSuite struct{ suite.Suite }

func TestEntrypoint(t *testing.T) { suite.Run(t, new(entrypointSuite)) }

func (s *entrypointSuite) TestVersionAndArgumentValidation() {
	out, err := exec.Command(executable, "--version").Output()
	s.Require().NoError(err)
	s.Equal("devsy-runtime-microsandbox test\n", string(out))
	for _, args := range [][]string{nil, {"unknown"}, {"serve", "extra"}} {
		// #nosec G204 -- private locally built binary and fixed invalid argument fixtures
		command := exec.Command(executable, args...)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		out, err = command.Output()
		s.Error(err)
		s.Empty(out)
		s.Contains(stderr.String(), "runtime-check")
	}
}

func (s *entrypointSuite) TestStartupLogging() {
	for _, tc := range []struct {
		name   string
		level  string
		levels []string
	}{
		{name: "default", levels: []string{"info", errorLevel}},
		{name: "debug", level: "debug", levels: []string{"info", errorLevel}},
		{name: "warn", level: "warn", levels: []string{errorLevel}},
	} {
		s.Run(tc.name, func() {
			s.T().Setenv("DEVSY_MSB_STARTUP_FIXTURE", "1")
			s.T().Setenv("DEVSY_LOG_LEVEL", tc.level)
			s.T().Setenv("DEVSY_LOG_FORMAT", "json")
			s.T().Setenv("MICROSANDBOX_MEMORY", "secret-canary-memory")
			s.T().Setenv("UNRELATED_SECRET", "secret-canary-environment")
			cmd := startupFixtureCommand(s.T())
			cmd.Env = os.Environ()
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			s.Require().ErrorAs(err, &exitErr)
			s.Equal(1, exitErr.ExitCode())
			s.Empty(stdout.String())
			s.NotContains(stderr.String(), "secret-canary")
			decoder := json.NewDecoder(&stderr)
			for _, level := range tc.levels {
				var record map[string]any
				s.Require().NoError(decoder.Decode(&record))
				s.Equal(level, record["level"])
				s.Equal("provider", record["component"])
				s.Equal("microsandbox", record["provider"])
				s.NotEmpty(record["ts"])
				s.NotEmpty(record["msg"])
			}
			var extra any
			s.ErrorIs(decoder.Decode(&extra), io.EOF)
		})
	}
}

func (s *entrypointSuite) TestStartupLoggerDebugFallback() {
	for _, tc := range []struct {
		name, level, debug  string
		wantDebug, wantInfo bool
	}{
		{"debug without level", unsetEnv, debugOn, true, true},
		{"debug with empty level", "", debugOn, true, true},
		{"info level wins over debug", infoLevel, debugOn, false, true},
		{"warn level wins over debug", warnLevel, debugOn, false, false},
		{"non-true debug ignored", unsetEnv, "1", false, true},
		{"both unset", unsetEnv, unsetEnv, false, true},
	} {
		s.Run(tc.name, func() {
			setOrUnsetEnv(s.T(), logLevelEnv, tc.level)
			setOrUnsetEnv(s.T(), debugEnv, tc.debug)
			s.T().Setenv("DEVSY_LOG_FORMAT", "json")
			logger := startupLogger()
			ctx := context.Background()
			s.Equal(tc.wantDebug, logger.Enabled(ctx, slog.LevelDebug))
			s.Equal(tc.wantInfo, logger.Enabled(ctx, slog.LevelInfo))
		})
	}
}

func (s *entrypointSuite) TestRealPluginHandshakeAndLogs() {
	client := s.pluginClient()
	info, err := client.Info(s.ctx(), &runtimev1.InfoRequest{})
	s.Require().NoError(err)
	s.NoError(runtimev1.ValidateInfo(info))
	s.Equal("test", info.GetDriverVersion())
	s.True(info.GetCapabilities().GetLogs())
	logs, err := client.Logs(s.ctx(), &runtimev1.LogsRequest{WorkspaceId: recreateWorkspaceID})
	s.Require().NoError(err)
	chunk, err := logs.Recv()
	s.Require().NoError(err)
	s.Equal([]byte("logs\x00\xff"), chunk.GetData())
	_, err = logs.Recv()
	s.ErrorIs(err, io.EOF)
}

func (s *entrypointSuite) TestRealPluginRejectsOldExecutionBackend() {
	s.T().Setenv("DEVSY_MSB_ENTRYPOINT_VERSION", "0.7.12")
	client := s.pluginClient()
	stream, err := client.Exec(s.ctx())
	s.Require().NoError(err)
	s.Require().NoError(stream.Send(execStart("echo")))
	_, err = stream.Recv()
	s.Equal(codes.FailedPrecondition, status.Code(err))
	s.ErrorContains(err, "MicroSandbox v0.7.13 or newer is required; found v0.7.12")
}

func (s *entrypointSuite) TestRealPluginNativeBackendFailure() {
	client := s.pluginClient()
	stream, err := client.Exec(s.ctx())
	s.Require().NoError(err)
	s.Require().NoError(stream.Send(execStart("echo")))
	frame, err := stream.Recv()
	s.Nil(frame)
	s.Equal(codes.Internal, status.Code(err))
	s.ErrorContains(err, "sandbox not found: devsy-workspace")
}

func (s *entrypointSuite) TestRealPluginReportsInvalidOption() {
	client := s.pluginClientWithEnv("MICROSANDBOX_MEMORY=abc")
	_, err := client.Info(s.ctx(), &runtimev1.InfoRequest{})
	s.Equal(codes.InvalidArgument, status.Code(err))
	s.ErrorContains(err, "invalid MICROSANDBOX_MEMORY")
	s.NotContains(err.Error(), "rpc error: code = InvalidArgument desc = rpc error")
	stream, err := client.Exec(s.ctx())
	s.Require().NoError(err)
	if err := stream.Send(execStart("echo")); err != nil {
		s.Require().ErrorIs(err, io.EOF)
	}
	_, err = stream.Recv()
	s.ErrorContains(err, "invalid MICROSANDBOX_MEMORY")
}

func (s *entrypointSuite) TestRealPluginReportsIncompatibleWorkspacePolicy() {
	client := s.pluginClientWithEnv(
		"MICROSANDBOX_WORKSPACE_STAT_VIRTUALIZATION=off",
		"MICROSANDBOX_WORKSPACE_HOST_PERMISSIONS=mirror",
	)
	_, err := client.Find(s.ctx(), &runtimev1.FindRequest{WorkspaceId: recreateWorkspaceID})
	s.Equal(codes.InvalidArgument, status.Code(err))
	s.NotContains(err.Error(), "Unrecognized")
}

func (s *entrypointSuite) pluginClient() runtimev1.RuntimeDriverClient {
	return s.pluginClientWithEnv()
}

func (s *entrypointSuite) pluginClientWithEnv(extraEnv ...string) runtimev1.RuntimeDriverClient {
	s.T().Helper()
	dir := s.T().TempDir()
	fixture := filepath.Join(dir, "msb")
	if runtime.GOOS == "windows" {
		fixture += ".exe"
	}
	s.writeFixture(fixture)
	cmd := exec.Command(executable, "serve")
	cmd.Env = append(
		os.Environ(),
		fixtureEnv+"=1",
		"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"MSB_HOME="+s.T().TempDir(),
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	client := hplugin.NewClient(&hplugin.ClientConfig{
		HandshakeConfig: sdkplugin.Handshake(),
		VersionedPlugins: map[int]hplugin.PluginSet{
			sdkplugin.ProtocolVersion: sdkplugin.ClientPlugins(),
		},
		Cmd:              cmd,
		SkipHostEnv:      true,
		AllowedProtocols: []hplugin.Protocol{hplugin.ProtocolGRPC},
		StartTimeout:     15 * time.Second,
	})
	s.T().Cleanup(client.Kill)
	rpc, err := client.Client()
	s.Require().NoError(err)
	raw, err := rpc.Dispense(sdkplugin.Name)
	s.Require().NoError(err)
	result, ok := raw.(runtimev1.RuntimeDriverClient)
	s.Require().True(ok)
	return result
}

func (s *entrypointSuite) writeFixture(path string) {
	s.T().Helper()
	self, err := os.Executable()
	s.Require().NoError(err)
	// #nosec G304 -- copy only this running test executable
	data, err := os.ReadFile(self)
	s.Require().NoError(err)
	// #nosec G306 G703 -- fixed msb filename in a private testing-owned directory; must be executable
	s.Require().NoError(os.WriteFile(path, data, 0o700))
}

func (s *entrypointSuite) ctx() context.Context {
	s.T().Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.T().Cleanup(cancel)
	return ctx
}

func execStart(command string) *runtimev1.ExecClientMessage {
	return &runtimev1.ExecClientMessage{
		Payload: &runtimev1.ExecClientMessage_Start{
			Start: &runtimev1.ExecStart{WorkspaceId: recreateWorkspaceID, Argv: []string{command}},
		},
	}
}

func msbFixture(args []string) int {
	if os.Getenv("DEVSY_MSB_ENTRYPOINT_CHECK_PATH_ENV") == "1" {
		for _, name := range []string{"MSB_PATH", "MSB_LIBKRUNFW_PATH", "MSB_CONFIG_PATH", "MSB_AGENTD_PATH"} {
			if _, ok := os.LookupEnv(name); ok {
				_, _ = fmt.Fprintln(os.Stderr, "unexpected runtime path variable: "+name)
				return 1
			}
		}
	}

	if len(args) == 0 {
		return 2
	}
	if err := recordMSBFixtureInvocation(args); err != nil {
		return 1
	}
	return runMSBFixture(args)
}

func runMSBFixture(args []string) int {
	switch args[0] {
	case "--version":
		_, _ = fmt.Fprintln(os.Stdout, "msb "+fixtureVersion())
	case "inspect":
		return inspectMSBFixture()
	case "logs":
		_, _ = os.Stdout.Write([]byte("logs\x00\xff"))
	case "load":
		return loadImageFixture()
	case imageCommand, "save":
		return imageCLIFixture(args[0])
	case "run":
	default:
		return 2
	}
	return 0
}

func loadImageFixture() int {
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return 1
	}
	return 0
}

func imageCLIFixture(command string) int {
	archive := os.Getenv("DEVSY_MSB_ENTRYPOINT_IMAGE_ARCHIVE")
	if archive == "" {
		return 1
	}
	if command == imageCommand {
		return 0
	}
	// #nosec G304 G703 -- the archive belongs to this test fixture.
	file, err := os.Open(archive)
	if err != nil {
		return 1
	}
	defer func() { _ = file.Close() }()
	if _, err := io.Copy(os.Stdout, file); err != nil {
		return 1
	}
	return 0
}

func inspectMSBFixture() int {
	if os.Getenv("DEVSY_MSB_ENTRYPOINT_EXISTING") == "0" {
		_, _ = fmt.Fprintln(os.Stderr, "sandbox not found")
		return 1
	}
	_, _ = fmt.Fprintln(os.Stdout, `{"name":"devsy-workspace","status":"Running"}`)
	return 0
}

func recordMSBFixtureInvocation(args []string) error {
	path := os.Getenv("DEVSY_MSB_ENTRYPOINT_RECORD")
	if path == "" {
		return nil
	}
	// #nosec G304 G703 -- The optional fixture log lives in a test-owned directory.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(args); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func fixtureVersion() string {
	if version := os.Getenv("DEVSY_MSB_ENTRYPOINT_VERSION"); version != "" {
		return version
	}
	return "0.7.13"
}

func startupFixtureCommand(t *testing.T) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &exec.Cmd{Path: executable, Args: []string{executable}}
}

// setOrUnsetEnv calls t.Setenv first so the original value is restored afterwards.
func setOrUnsetEnv(t *testing.T, key, value string) {
	t.Helper()
	t.Setenv(key, value)
	if value == unsetEnv {
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}
