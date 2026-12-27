package upstream

import (
	"testing"

	"github.com/h2non/gock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/config"
)

func TestNewCRANProvider(t *testing.T) {
	var empty config.Value
	for _, url := range []string{
		"https://CRAN.R-project.org/package=data.table",
		"https://cran.r-project.org/web/packages/data.table/",
		"http://cran.r-project.org/web/packages/data.table/index.html#downloads",
		"https://cloud.r-project.org/src/contrib/data.table_1.16.0.tar.gz",
		"https://cran.r-project.org/src/contrib/Archive/data.table/data.table_1.9-2.tar.gz",
	} {
		p := NewVersionProvider(url, empty)
		require.NotNil(t, p, url)
		assert.True(t, p.Equal(&cranProvider{packageName: "data.table"}), url)
		assert.False(t, p.Equal(&cranProvider{packageName: "other"}), url)
		assert.False(t, p.Equal(&pypiProvider{packageName: "data.table"}), url)
	}

	for _, url := range []string{
		"https://example.org/package=data.table",
		"https://notcran.r-project.org/package=data.table",
		"https://cran.r-project.org/package=",
		"https://cran.r-project.org/package=../other",
		"https://cran.r-project.org/src/contrib/PACKAGES",
		"https://cran.r-project.org/src/contrib/pkg_latest.tar.gz",
	} {
		assert.Nil(t, newCRANProvider(url), url)
	}
}

func TestCRANLatestVersion(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		want    Version
		wantErr error
	}{
		{"release", 200, "Package: MASS\nVersion: 7.3.60\n", "7.3.60", nil},
		{"hyphen", 200, "Version: 7.3-60\r\nPackage: MASS\r\n", "7.3-60", nil},
		{"other package", 200, "Package: other\nVersion: 1.0", "", ErrVersionNotFound},
		{"continuation", 200, "Package: MASS\nDescription: Example\n  Version: 1.0", "", ErrVersionNotFound},
		{"invalid", 200, "Package: MASS\nVersion: 1.0-dev", "", ErrVersionNotFound},
		{"missing", 404, "", "", ErrVersionNotFound},
		{"server error", 503, "", "", ErrProviderError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer gock.Off()
			gock.New("https://cran.r-project.org").
				Get("/web/packages/MASS/DESCRIPTION").
				Reply(tc.status).
				BodyString(tc.body)

			p := newCRANProvider("https://cran.r-project.org/package=MASS")
			got, err := p.LatestVersion()
			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}
