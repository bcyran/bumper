package bumper

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/bcyran/bumper/internal/testutils"
	"github.com/bcyran/bumper/pack"
	"github.com/bcyran/bumper/upstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeOutdatedPackage(dir string, pkgver string, pkgrel string, upstreamVersion string) *pack.Package {
	return &pack.Package{
		Path: dir,
		Srcinfo: &pack.Srcinfo{
			FullVersion: &pack.FullVersion{
				Pkgver: pack.Version(pkgver),
				Pkgrel: pkgrel,
			},
		},
		UpstreamVersion: upstream.Version(upstreamVersion),
		IsOutdated:      true,
	}
}

func pkgbuildString(pkgver string, pkgrel string) string {
	pkgBuildTemplate := `
pkgname=foo
pkgver={pkgver}
pkgrel={pkgrel}
url='https://foo.bar/{version}/baz'
`
	pkgbuild := strings.ReplaceAll(pkgBuildTemplate, "{pkgver}", pkgver)
	return strings.ReplaceAll(pkgbuild, "{pkgrel}", pkgrel)
}

func TestBumpAction_Success(t *testing.T) {
	versionBefore := "1.0.0"
	pkgrelBefore := "2"
	expectedVersion := "2.0.0"
	expectedPkgrel := "1"
	expectedSrcinfo := "expected_srcinfo"
	expectedPkgbuild := pkgbuildString(expectedVersion, expectedPkgrel)

	// build our Package struct and write PKGBUILD
	pkg := makeOutdatedPackage(t.TempDir(), versionBefore, pkgrelBefore, expectedVersion)
	err := os.WriteFile(pkg.PkgbuildPath(), []byte(pkgbuildString(versionBefore, pkgrelBefore)), 0o644)
	require.Nil(t, err)

	// mock return values for two command runs
	commandRetvals := []testutils.CommandRunnerRetval{
		{Stdout: []byte{}, Err: nil},                // retval for updpkgsums
		{Stdout: []byte(expectedSrcinfo), Err: nil}, // retval for makepkg --printsrcinfo
	}
	fakeCommandRunner, commandRuns := testutils.MakeFakeCommandRunner(&commandRetvals)

	// execute the action with our mocked command runner
	action := NewBumpAction(fakeCommandRunner)
	result := action.Execute(pkg)

	// result assertions
	assert.Equal(t, ActionSuccessStatus, result.GetStatus())
	assert.Equal(t, "bumped", result.String())

	// PKGBUILD assertions
	pkgbuild, _ := os.ReadFile(pkg.PkgbuildPath())
	assert.Equal(t, expectedPkgbuild, string(pkgbuild))

	// updpkgsums command has been ran
	expectedUpdpkgsumsCommand := testutils.CommandRunnerParams{
		Cwd: pkg.Path, Command: "updpkgsums", Args: nil,
	}
	assert.Equal(t, expectedUpdpkgsumsCommand, (*commandRuns)[0])

	// makepkg --printsrcinfo has been ran and result written to .SRCINFO
	expectedMakepkgCommand := testutils.CommandRunnerParams{
		Cwd: pkg.Path, Command: "makepkg", Args: []string{"--printsrcinfo"},
	}
	assert.Equal(t, expectedMakepkgCommand, (*commandRuns)[1])
	srcinfo, _ := os.ReadFile(pkg.SrcinfoPath())
	assert.Equal(t, expectedSrcinfo, string(srcinfo))
}

func TestUpdateDerivedPkgver(t *testing.T) {
	for _, tc := range []struct {
		pkgbuild string
		current  string
		latest   string
		want     string
	}{
		{
			"_pkgver=1.2-3\npkgver=${_pkgver//-/.}\nsource=(pkg_${_pkgver}.tar.gz)\n# 1.2.3",
			"1.2.3", "1.2-4",
			"_pkgver=1.2-4\npkgver=${_pkgver//-/.}\nsource=(pkg_${_pkgver}.tar.gz)\n# 1.2.3",
		},
		{
			"_cranver='1.2.3'\npkgver=\"${_cranver//[:-]/.}\"",
			"1.2.3", "1.3-1",
			"_cranver='1.3-1'\npkgver=\"${_cranver//[:-]/.}\"",
		},
		{
			"_pkgver=1.2-3\npkgver=${_pkgver//-/.}",
			"1.2.3", "1.3.0",
			"_pkgver=1.3.0\npkgver=${_pkgver//-/.}",
		},
	} {
		got, err := updatePkgver(tc.pkgbuild, tc.current, tc.latest)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
}

func TestBumpAction_UnsafePkgver(t *testing.T) {
	for _, pkgbuild := range []string{
		"pkgver=1.2.3",
		"_pkgver=1.0-1\npkgver=${_pkgver//-/.}",
		"_pkgver=1.2-3\npkgver=${_cranver//-/.}",
		"_pkgver=1.2-3\n_pkgver=1.2-3\npkgver=${_pkgver//-/.}",
	} {
		pkg := makeOutdatedPackage(t.TempDir(), "1.2.3", "2", "1.2-4")
		original := []byte(pkgbuild + "\npkgrel=2\n")
		require.NoError(t, os.WriteFile(pkg.PkgbuildPath(), original, 0o644))

		runner, runs := testutils.MakeFakeCommandRunner(&[]testutils.CommandRunnerRetval{})
		result := NewBumpAction(runner).Execute(pkg)
		assert.ErrorIs(t, result.GetError(), ErrBumpAction)
		assert.Empty(t, *runs)
		got, err := os.ReadFile(pkg.PkgbuildPath())
		require.NoError(t, err)
		assert.Equal(t, original, got)
	}
}

func TestBumpAction_Skip(t *testing.T) {
	// bump should be skipped because package is not outdated
	pkg := &pack.Package{IsOutdated: false}

	fakeCommandRunner, commandRuns := testutils.MakeFakeCommandRunner(&[]testutils.CommandRunnerRetval{})
	action := NewBumpAction(fakeCommandRunner)
	result := action.Execute(pkg)

	// result assertions
	assert.Equal(t, ActionSkippedStatus, result.GetStatus())
	assert.Equal(t, "", result.String())
	// command assertions
	assert.Len(t, *commandRuns, 0) // no commands ran
}

func TestBumpAction_FailBump(t *testing.T) {
	// bump should fail because there's no PKGBUILD file
	pkg := makeOutdatedPackage(t.TempDir(), "", "", "")

	fakeCommandRunner, _ := testutils.MakeFakeCommandRunner(&[]testutils.CommandRunnerRetval{})
	action := NewBumpAction(fakeCommandRunner)
	result := action.Execute(pkg)

	assert.Equal(t, ActionFailedStatus, result.GetStatus())
	assert.Equal(t, "bump failed", result.String())
	assert.ErrorContains(t, result.GetError(), "PKGBUILD: no such file or directory")
	assert.ErrorContains(t, result.GetError(), "bump action error")
}

func TestBumpAction_FailUpdpkgsums(t *testing.T) {
	pkg := makeOutdatedPackage(t.TempDir(), "", "", "")
	err := os.WriteFile(pkg.PkgbuildPath(), []byte(pkgbuildString("", "")), 0o644)
	require.Nil(t, err)

	const expectedErr = "omg, updpkgsums failed"
	commandRetvals := []testutils.CommandRunnerRetval{
		{Stdout: []byte{}, Err: errors.New(expectedErr)}, // retval for updpkgsums
	}
	fakeCommandRunner, _ := testutils.MakeFakeCommandRunner(&commandRetvals)

	action := NewBumpAction(fakeCommandRunner)
	result := action.Execute(pkg)

	assert.Equal(t, ActionFailedStatus, result.GetStatus())
	assert.Equal(t, "updpkgsums failed", result.String())
	assert.ErrorContains(t, result.GetError(), expectedErr)
	assert.ErrorContains(t, result.GetError(), "bump action error")
}

func TestBumpAction_FailMakepkg(t *testing.T) {
	pkg := makeOutdatedPackage(t.TempDir(), "", "", "")
	err := os.WriteFile(pkg.PkgbuildPath(), []byte(pkgbuildString("", "")), 0o644)
	require.Nil(t, err)

	const expectedErr = "oh no, poor makepkg error"
	commandRetvals := []testutils.CommandRunnerRetval{
		{Stdout: []byte{}, Err: nil},                     // retval for updpkgsums
		{Stdout: []byte{}, Err: errors.New(expectedErr)}, // retval for makepkg
	}
	fakeCommandRunner, _ := testutils.MakeFakeCommandRunner(&commandRetvals)

	action := NewBumpAction(fakeCommandRunner)
	result := action.Execute(pkg)

	assert.Equal(t, ActionFailedStatus, result.GetStatus())
	assert.Equal(t, "makepkg failed", result.String())
	assert.ErrorContains(t, result.GetError(), expectedErr)
	assert.ErrorContains(t, result.GetError(), "bump action error")
}
