package lifecycle

import (
	"path/filepath"
	"time"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/plat"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
	"github.com/waypointmu/lsinst/internal/semver"
	"github.com/waypointmu/lsinst/internal/uistate"
)

// globalStateBase is where a global install keeps its records (a variable so a test can point it elsewhere).
var globalStateBase = plat.GlobalStateBase()

// FindInstalled looks for an install of the app: in the person's own state, and in the system's (a global install). An
// install for this person comes first, unless the process is root (whose "own" state is not where a person's install
// lives). thisVersion is the installer's, to say whether it is newer than what is there.
func FindInstalled(app, thisVersion string, opt Options) *uistate.InstalledInfo {
	env := detect.Current(opt.Env)
	if opt.Home != "" {
		env.UserHome = opt.Home
	}
	if opt.StateBase != "" {
		env.StateBase = opt.StateBase
	}
	bases := []struct {
		base  string
		scope string
	}{{env.StateBase, "user"}, {globalStateBase, "global"}}
	if plat.IsRoot() {
		bases[0], bases[1] = bases[1], bases[0]
	}
	for _, b := range bases {
		if b.base == "" || !filepath.IsAbs(b.base) {
			continue
		}
		store, err := registry.New(b.base)
		if err != nil {
			continue
		}
		rec, err := store.Load(app)
		if err != nil || rec.Scope == record.ScopeStaged {
			continue
		}
		return installedInfo(rec, thisVersion)
	}
	return nil
}

func installedInfo(rec record.Record, thisVersion string) *uistate.InstalledInfo {
	info := &uistate.InstalledInfo{
		Version: rec.Version,
		Scope:   string(rec.Scope),
		Prefix:  rec.Prefix,
	}
	if !rec.UpdatedAt.IsZero() {
		info.Updated = rec.UpdatedAt.Local().Format(time.DateOnly)
	}
	switch {
	case rec.Version == thisVersion:
		info.Relation = "same"
	case semver.Newer(rec.Version, thisVersion):
		info.Relation = "newer"
	default:
		info.Relation = "older"
	}
	if rec.ManagedBy != nil {
		info.Locked = "it is owned by " + *rec.ManagedBy + ": use the package manager"
	} else if rec.UpdatePolicy == record.UpdatePackageManager {
		info.Locked = "it is installed by a package manager: use it to change or remove it"
	}
	if rec.Selection != nil {
		info.Components = rec.Selection.Components
		info.Options = rec.Selection.Options
		info.AddPath = rec.Selection.AddPath
		info.Offered = rec.Selection.Offered
	} else {
		for _, c := range rec.Components {
			info.Components = append(info.Components, c.ID)
		}
	}
	return info
}
