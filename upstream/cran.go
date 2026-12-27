package upstream

import (
	"bufio"
	"fmt"
	"regexp"
	"strings"
)

const (
	cranHost    = `^(?i:https?://(?:cran|cloud)\.r-project\.org)/`
	cranName    = `([A-Za-z][A-Za-z0-9.]*[A-Za-z0-9])`
	cranVersion = `[0-9]+(?:[.-][0-9]+)+`
)

var (
	cranPackageURLs = []*regexp.Regexp{
		regexp.MustCompile(cranHost + `package=` + cranName + `/?$`),
		regexp.MustCompile(cranHost + `web/packages/` + cranName + `(?:/index\.html|/)?$`),
		regexp.MustCompile(cranHost + `src/contrib/(?:Archive/[^/]+/)?` + cranName + `_` + cranVersion + `\.tar\.gz$`),
	}
	cranVersionPattern = regexp.MustCompile(`^` + cranVersion + `$`)
)

type cranProvider struct {
	packageName string
}

func newCRANProvider(url string) *cranProvider {
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		url = url[:i]
	}
	for _, pattern := range cranPackageURLs {
		if match := pattern.FindStringSubmatch(url); match != nil {
			return &cranProvider{packageName: match[1]}
		}
	}
	return nil
}

func (cran *cranProvider) Equal(other interface{}) bool {
	p, ok := other.(*cranProvider)
	return ok && cran.packageName == p.packageName
}

func (cran *cranProvider) LatestVersion() (Version, error) {
	url := fmt.Sprintf("https://cran.r-project.org/web/packages/%s/DESCRIPTION", cran.packageName)
	body, err := httpGet(url, nil)
	if err != nil {
		return "", err
	}
	defer body.Close()

	// Read top-level DESCRIPTION fields only. Indented lines continue the preceding field.
	var name, version string
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		field, value, _ := strings.Cut(scanner.Text(), ":")
		switch field {
		case "Package":
			name = strings.TrimSpace(value)
		case "Version":
			version = strings.TrimSpace(value)
		}
		if name == cran.packageName && cranVersionPattern.MatchString(version) {
			return Version(version), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("%w: reading %s: %w", ErrRequestError, url, err)
	}
	return "", ErrVersionNotFound
}
