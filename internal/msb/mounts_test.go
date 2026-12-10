package msb

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/suite"
)

const (
	testFileSrc = "/host/app.conf"
	testFileDst = "/etc/app.conf"
)

type mountsSuite struct {
	suite.Suite
}

func TestMounts(t *testing.T) { suite.Run(t, new(mountsSuite)) }

func (s *mountsSuite) TestMountArgsFileSource() {
	args := mountArgs([]Mount{{Target: testFileDst, Source: testFileSrc, File: true}})
	s.Equal([]string{"--mount-file", testFileSrc + ":" + testFileDst}, args)
}

func (s *mountsSuite) TestMountArgsReadOnlyFileSource() {
	args := mountArgs([]Mount{
		{Target: testFileDst, Source: testFileSrc, File: true, ReadOnly: true},
	})
	s.Equal([]string{"--mount-file", testFileSrc + ":" + testFileDst + ":ro"}, args)
}

func (s *mountsSuite) TestMountArgsDirectorySource() {
	args := mountArgs([]Mount{{Target: testBindDst, Source: testBindSrc}})
	s.Equal([]string{"--mount-dir", testBindSrc + ":" + testBindDst}, args)
}

func (s *mountsSuite) TestResolveHostMountsMarksRegularFile() {
	file := s.writeFile(filepath.Join(s.T().TempDir(), "app.conf"))
	got := s.resolveOne(Mount{Source: file, Target: testFileDst})
	s.True(got.File)
	s.Equal(s.realPath(file), got.Source)
}

func (s *mountsSuite) TestResolveHostMountsKeepsDirectory() {
	dir := s.T().TempDir()
	got := s.resolveOne(Mount{Source: dir, Target: testBindDst})
	s.False(got.File)
	s.Equal(s.realPath(dir), got.Source)
}

func (s *mountsSuite) TestResolveHostMountsKeepsMissingSource() {
	missing := filepath.Join(s.T().TempDir(), "missing")
	got := s.resolveOne(Mount{Source: missing, Target: testBindDst})
	s.False(got.File)
	s.Equal(missing, got.Source)
}

func (s *mountsSuite) TestResolveHostMountsFollowsSymlinkToFile() {
	root := s.T().TempDir()
	file := s.writeFile(filepath.Join(root, "app.conf"))
	link := filepath.Join(root, "link.conf")
	if err := os.Symlink(file, link); err != nil {
		if runtime.GOOS == testWindows && deniedSymlink(err) {
			s.T().Skip("creating symlinks requires privilege on this Windows account")
		}
		s.Require().NoError(err)
	}
	mounts := []Mount{{Source: link, Target: testFileDst}}
	got := s.resolveOne(mounts[0])
	s.True(got.File)
	s.Equal(s.realPath(file), got.Source)
	s.False(mounts[0].File, "caller mounts must not be modified")
}

func (s *mountsSuite) TestResolveHostMountsIgnoresVolumesAndTmpfs() {
	file := s.writeFile(filepath.Join(s.T().TempDir(), "app.conf"))
	mounts := []Mount{
		{Volume: testVolume, Source: file, Target: "/named"},
		{Tmpfs: true, Source: file, Target: "/scratch"},
	}
	got, err := resolveHostMounts(mounts)
	s.Require().NoError(err)
	s.Equal(mounts, got)
}

func (s *mountsSuite) resolveOne(m Mount) Mount {
	got, err := resolveHostMounts([]Mount{m})
	s.Require().NoError(err)
	s.Require().Len(got, 1)
	return got[0]
}

func (s *mountsSuite) writeFile(path string) string {
	s.Require().NoError(os.WriteFile(path, []byte("[core]\n"), 0o600))
	return path
}

func (s *mountsSuite) realPath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	s.Require().NoError(err)
	return resolved
}
