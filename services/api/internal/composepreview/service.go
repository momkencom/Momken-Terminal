package composepreview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Project struct {
	Root      string
	Target    string
	OutputDir string
}
type Preview struct {
	MethodFQN     string
	Name          string
	PreviewParams map[string]string
}
type ListResult struct {
	Project  string
	Previews []Preview
}
type Image struct {
	Name string
	Path string
	Data []byte
}
type RenderResult struct {
	Project  string
	Previews []Preview
	Images   []Image
	Output   string
}
type Service struct {
	projects map[string]Project
	android  string
}

var fqnPattern = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*(\\.[A-Za-z_][A-Za-z0-9_]*){2,}$")

func New(projects map[string]Project, androidPath string) *Service {
	cp := make(map[string]Project, len(projects))
	for k, v := range projects {
		cp[k] = v
	}
	if strings.TrimSpace(androidPath) == "" {
		androidPath = "android"
	}
	return &Service{projects: cp, android: androidPath}
}
func (s *Service) project(name string) (Project, error) {
	p, ok := s.projects[name]
	if !ok {
		return Project{}, fmt.Errorf("project %q is not in the Compose Preview allowlist", name)
	}
	root, err := filepath.Abs(p.Root)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return Project{}, errors.New("project root is unavailable")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || resolved != root {
		return Project{}, errors.New("project root must not be a symlink")
	}
	if p.Target == "" || !strings.HasPrefix(p.Target, ":") || strings.ContainsAny(p.Target, " ;|&") {
		return Project{}, errors.New("invalid Gradle target configured for project")
	}
	p.Root = root
	if p.OutputDir == "" {
		p.OutputDir = filepath.Join(filepath.Dir(root), "artifacts", "compose-previews")
	}
	output, err := filepath.Abs(p.OutputDir)
	if err != nil {
		return Project{}, err
	}
	rel, err := filepath.Rel(filepath.Dir(root), output)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Project{}, errors.New("preview output must stay inside the project workspace")
	}
	p.OutputDir = output
	return p, nil
}
func validateFQN(fqn string) error {
	if len(fqn) > 240 || !fqnPattern.MatchString(fqn) {
		return fmt.Errorf("invalid Compose Preview fully-qualified name %q", fqn)
	}
	return nil
}
func (s *Service) run(ctx context.Context, p Project, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.android, args...)
	cmd.Dir = p.Root
	sdk := filepath.Join(os.Getenv("HOME"), "Android", "Sdk")
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(s.android)+":"+os.Getenv("PATH"), "ANDROID_HOME="+sdk, "ANDROID_SDK_ROOT="+sdk)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		if len(msg) > 12000 {
			msg = msg[len(msg)-12000:]
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Android CLI timed out: %w", ctx.Err())
		}
		return nil, fmt.Errorf("Android CLI failed: %w: %s", err, msg)
	}
	return stdout.Bytes(), nil
}
func (s *Service) List(ctx context.Context, name string) (ListResult, error) {
	p, err := s.project(name)
	if err != nil {
		return ListResult{}, err
	}
	raw, err := s.run(ctx, p, "preview", "list", p.Target, "--all", "--format=json")
	if err != nil {
		return ListResult{}, err
	}
	var payload struct {
		Success     bool
		GlobalError string
		Previews    []Preview
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ListResult{}, fmt.Errorf("Android CLI returned invalid preview JSON: %w", err)
	}
	if !payload.Success {
		return ListResult{}, fmt.Errorf("preview discovery failed: %s", payload.GlobalError)
	}
	return ListResult{Project: name, Previews: payload.Previews}, nil
}
func (s *Service) Render(ctx context.Context, name string, fqns []string) (RenderResult, error) {
	p, err := s.project(name)
	if err != nil {
		return RenderResult{}, err
	}
	list, err := s.List(ctx, name)
	if err != nil {
		return RenderResult{}, err
	}
	if len(fqns) == 0 {
		for _, preview := range list.Previews {
			fqns = append(fqns, preview.MethodFQN)
		}
	}
	if len(fqns) == 0 {
		return RenderResult{}, errors.New("no @Preview functions were discovered")
	}
	if len(fqns) > 8 {
		return RenderResult{}, errors.New("at most 8 previews can be rendered per request")
	}
	for _, fqn := range fqns {
		if err := validateFQN(fqn); err != nil {
			return RenderResult{}, err
		}
	}
	if err := os.MkdirAll(p.OutputDir, 0750); err != nil {
		return RenderResult{}, fmt.Errorf("create preview output directory: %w", err)
	}
	_ = filepath.WalkDir(p.OutputDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".png") {
			return os.Remove(path)
		}
		return nil
	})
	args := []string{"preview", "render", p.Target, "--component-tree", "--daemon", "--output", p.OutputDir, "--format=json"}
	for _, fqn := range fqns {
		args = append(args, "--fqn="+fqn)
	}
	raw, err := s.run(ctx, p, args...)
	if err != nil {
		return RenderResult{}, err
	}
	result := RenderResult{Project: name, Previews: list.Previews, Output: strings.TrimSpace(string(raw))}
	err = filepath.WalkDir(p.OutputDir, func(path string, file os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if file.IsDir() || !strings.HasSuffix(strings.ToLower(file.Name()), ".png") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if len(data) < 8 || !bytes.Equal(data[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
			return fmt.Errorf("renderer output %s is not a valid PNG", file.Name())
		}
		result.Images = append(result.Images, Image{Name: file.Name(), Path: path, Data: data})
		if len(result.Images) >= 8 {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return RenderResult{}, err
	}
	if len(result.Images) == 0 {
		return RenderResult{}, errors.New("Android CLI completed but produced no PNG files")
	}
	return result, nil
}
