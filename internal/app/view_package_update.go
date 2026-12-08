package app

import (
	"context"
)

type packageUpdateState struct {
	open, checking, installing, installed bool
	applying                              bool
	release                               *packageRelease
	err                                   string
	install                               func(context.Context, packageRelease, func()) error
	restart                               func()
}

func (p *packageUpdateState) canInstall() bool {
	return p.install != nil && p.release != nil && trustedDebianAsset(*p.release)
}

func (s *shell) startPackageInstall() {
	p := &s.packageUpdate
	if p.checking || p.installing || p.installed || !p.canInstall() {
		return
	}
	p.installing = true
	p.applying = false
	p.err = ""
	release, install := *p.release, p.install
	go func() {
		err := install(context.Background(), release, func() {
			s.update(func() { p.applying = true })
		})
		s.update(func() {
			p.installing = false
			p.applying = false
			p.err = safeError(err)
			if err == nil {
				p.installed = true
				s.availableUpdate = ""
			}
		})
	}()
}

func (s *shell) packageUpdateView() {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_package_update.go
}

func packageUpdateStatus(text string) {
	// uiport: stub. Original: git show 6290ff7:internal/app/view_package_update.go
}
