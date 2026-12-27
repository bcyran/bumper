package bumper

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/bcyran/bumper/pack"
)

const newPkgrel = "pkgrel=1"

var (
	pkgrelPattern = regexp.MustCompile(`pkgrel=\d`)
	derivedPkgver = regexp.MustCompile(`(?m)^pkgver="?\$\{(_pkgver|_cranver)//(?:-|\[:-\])/\.\}"?[ \t]*$`)
	rawPkgver     = regexp.MustCompile(`(?m)^(_pkgver|_cranver)=["']?([0-9]+(?:[.-][0-9]+)+)["']?[ \t]*$`)
	ErrBumpAction = errors.New("bump action error")
)

type bumpActionResult struct {
	BaseActionResult
	bumpOk       bool
	updpkgsumsOk bool
	makepkgOk    bool
}

func (result *bumpActionResult) String() string {
	if result.Status == ActionSkippedStatus {
		return ""
	}
	if !result.bumpOk {
		return "bump failed"
	}
	if !result.updpkgsumsOk {
		return "updpkgsums failed"
	}
	if !result.makepkgOk {
		return "makepkg failed"
	}
	return "bumped"
}

type BumpAction struct {
	commandRunner CommandRunner
}

func NewBumpAction(commandRunner CommandRunner) *BumpAction {
	return &BumpAction{commandRunner: commandRunner}
}

func (action *BumpAction) Execute(pkg *pack.Package) ActionResult {
	actionResult := &bumpActionResult{}

	if !pkg.IsOutdated {
		actionResult.Status = ActionSkippedStatus
		return actionResult
	}

	if err := action.bump(pkg); err != nil {
		actionResult.Status = ActionFailedStatus
		actionResult.Error = fmt.Errorf("%w: %w", ErrBumpAction, err)
		actionResult.bumpOk = false
		return actionResult
	}
	actionResult.bumpOk = true

	if err := action.updpkgsums(pkg); err != nil {
		actionResult.Status = ActionFailedStatus
		actionResult.Error = fmt.Errorf("%w: %w", ErrBumpAction, err)
		actionResult.updpkgsumsOk = false
		return actionResult
	}
	actionResult.updpkgsumsOk = true

	if err := action.makepkg(pkg); err != nil {
		actionResult.Status = ActionFailedStatus
		actionResult.Error = fmt.Errorf("%w: %w", ErrBumpAction, err)
		actionResult.makepkgOk = false
		return actionResult
	}
	actionResult.makepkgOk = true

	actionResult.Status = ActionSuccessStatus

	return actionResult
}

func (action *BumpAction) bump(pkg *pack.Package) error {
	pkgbuild, err := os.ReadFile(pkg.PkgbuildPath())
	if err != nil {
		return fmt.Errorf("PKGBUILD reading error: %w", err)
	}
	updatedPkgbuild, err := updatePkgver(
		string(pkgbuild), pkg.Pkgver.GetVersionStr(), pkg.UpstreamVersion.GetVersionStr(),
	)
	if err != nil {
		return err
	}
	if pkg.Pkgrel != "1" {
		updatedPkgbuild = pkgrelPattern.ReplaceAllString(updatedPkgbuild, newPkgrel)
	}
	err = os.WriteFile(pkg.PkgbuildPath(), []byte(updatedPkgbuild), 0o644)
	if err != nil {
		return fmt.Errorf("PKGBUILD writing error: %w", err)
	}
	return nil
}

func updatePkgver(pkgbuild, current, latest string) (string, error) {
	// CRAN tarballs can use 1.2-3 while .SRCINFO reports 1.2.3.
	// Update the upstream literal and leave the shell substitution intact.
	if ref := derivedPkgver.FindStringSubmatch(pkgbuild); ref != nil {
		matches := rawPkgver.FindAllStringSubmatchIndex(pkgbuild, 2)
		if len(matches) != 1 {
			return "", fmt.Errorf("expected a single version assignment for %s", ref[1])
		}
		match := matches[0]
		name := pkgbuild[match[2]:match[3]]
		start, end := match[4], match[5]
		if name != ref[1] || strings.ReplaceAll(pkgbuild[start:end], "-", ".") != current {
			return "", fmt.Errorf("could not match %s to pkgver %s", ref[1], current)
		}
		return pkgbuild[:start] + latest + pkgbuild[end:], nil
	}
	if strings.Contains(latest, "-") {
		return "", fmt.Errorf("cannot write upstream version %s directly to pkgver", latest)
	}
	return strings.ReplaceAll(pkgbuild, current, latest), nil
}

func (action *BumpAction) updpkgsums(pkg *pack.Package) error {
	_, err := action.commandRunner(pkg.Path, "updpkgsums")
	return err
}

func (action *BumpAction) makepkg(pkg *pack.Package) error {
	srcinfo, err := action.commandRunner(pkg.Path, "makepkg", "--printsrcinfo")
	if err != nil {
		return err
	}
	err = os.WriteFile(pkg.SrcinfoPath(), srcinfo, 0o644)
	if err != nil {
		return fmt.Errorf(".SRCINFO writing error: %w", err)
	}
	return nil
}
