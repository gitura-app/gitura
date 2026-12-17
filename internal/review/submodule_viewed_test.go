package review

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/ghapi"
	"app/internal/model"
)

func TestSetFileViewed_SubmoduleFileWithoutPR_KeptInDatabaseUntilChangeDiffers(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	app.prSubmodules["lib"].checkedAt = time.Now()
	f := app.bumpFile(app.prSubmodules["lib"], "lib/b.txt", false)
	f.SHA = new("blob1")

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, true)))
	assert.True(t, app.prFileDTO(f).Viewed)
	assert.True(t, app.prFileDTO(f).ViewedLocal)
	assert.False(t, app.prFileDTO(app.bumpFile(app.prSubmodules["lib"], "lib/a.txt", false)).ViewedLocal, "a.txt is in the submodule PR")

	app.subViewed = nil
	app.loadSubViewed()
	assert.True(t, app.prFileDTO(f).Viewed, "the mark outlives a reload")

	f.SHA = new("blob2") // a binary file's new content: no patch to tell it apart
	app.loadSubViewed()
	assert.False(t, app.prFileDTO(f).Viewed)
	rows, err := app.listSubViewed()
	require.NoError(t, err)
	assert.Empty(t, rows, "a stale mark is deleted")
}

func TestSetFileViewed_DirectoryTurnedNestedSubmodule_MarksKeptPerRepoAcrossReload(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	lib := app.prSubmodules["lib"]
	lib.pr, lib.checkedAt = nil, time.Now()
	removed := &github.CommitFile{Filename: new("lib/vendor/a.txt"), Status: new("removed"), Patch: new("@@ -1 +0,0 @@\n-x")}
	added := &github.CommitFile{Filename: new("lib/vendor/a.txt"), Status: new("added"), Patch: new("@@ -0,0 +1 @@\n+y")}
	lib.Files = append(lib.Files, removed)
	vendor := &prSubmodule{SubmoduleChanges: ghapi.SubmoduleChanges{Files: []*github.CommitFile{added}}, path: "lib/vendor", to: "v2", in: lib, checkedAt: time.Now()}
	app.prSubmodules["lib/vendor"] = vendor
	app.prSubmoduleOf[removed], app.prSubmoduleOf[added] = lib, vendor

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/vendor/a.txt", false, true)))
	require.NoError(t, viewedErr(app.SetFileViewed("lib/vendor", "lib/vendor/a.txt", false, true)))
	app.loadSubViewed()
	assert.True(t, app.prFileDTO(removed).Viewed)
	assert.True(t, app.prFileDTO(added).Viewed)

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/vendor/a.txt", false, false)))
	app.loadSubViewed()
	assert.False(t, app.prFileDTO(removed).Viewed)
	assert.True(t, app.prFileDTO(added).Viewed, "unmarking the removed file leaves the added one's mark")
}

func TestSetFileViewed_SubmodulePRMarkDismissedOnGitHub_ClearsCachedMarkAndReroutes(t *testing.T) {
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"files":{"nodes":[],"pageInfo":{"hasNextPage":false}}}}}}`))
	})
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/so/sr/pulls/5":
			_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"},"base":{"sha":"retargeted"}}`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	s := app.prSubmodules["lib"]
	app.viewedFiles = map[fileID]bool{{"lib", "lib/a.txt", false}: true}
	s.checkedAt = time.Now().Add(-2 * time.Minute)

	rerouted, err := app.SetFileViewed("lib", "lib/b.txt", false, true)

	require.NoError(t, err)
	assert.True(t, rerouted, "a.txt's row has to drop its mark")
	assert.False(t, app.prFileDTO(app.bumpFile(s, "lib/a.txt", false)).Viewed)
}

func TestSetFileViewed_WholeTreeFile_MarkSurvivesLoadingItsContent(t *testing.T) {
	app := addedSubApp(t)
	_, err := app.GetPRFiles()
	require.NoError(t, err)

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, true)))
	_, err = app.GetFileDiff("lib", "lib/b.txt", false)
	require.NoError(t, err)
	app.loadSubViewed()

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	assert.True(t, files[2].Viewed)
}

// binApp is an App whose fake GitHub answers compares and trees of submodule so/sr from bump, keyed by URL path.
func binApp(t *testing.T, bump map[string]string) *Session {
	t.Helper()
	return subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case strings.HasSuffix(r.URL.Path, "/pulls"):
			_, _ = w.Write([]byte(`[]`))
		case bump[r.URL.Path] != "":
			_, _ = w.Write([]byte(bump[r.URL.Path]))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
}

// markBin marks lib/c.bin of the bump from..to viewed, and reports whether the mark holds on the bump from2..to2.
func markBin(t *testing.T, app *Session, from, to, from2, to2 string) bool {
	t.Helper()
	s := app.loadSubmodule(nil, "lib", from, to)
	require.False(t, s.failed, s.Unavailable)
	app.prSubmodules["lib"] = s
	for _, f := range s.Files {
		app.prSubmoduleOf[f] = s
	}
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/c.bin", false, true)))
	require.True(t, app.subViewedNow(s, app.bumpFile(s, "lib/c.bin", false)))
	s2 := app.loadSubmodule(nil, "lib", from2, to2)
	require.False(t, s2.failed, s2.Unavailable)
	return app.subViewedNow(s2, app.bumpFile(s2, "lib/c.bin", false))
}

func TestSetFileViewed_BackwardsBinaryBumpWhoseNewSideChangesAgain_MarkClears(t *testing.T) {
	app := binApp(t, map[string]string{
		"/repos/so/sr/compare/O...N1": `{"status":"behind"}`,
		"/repos/so/sr/git/trees/O":    `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO"}]}`,
		"/repos/so/sr/compare/N1...O": binFile,
		"/repos/so/sr/git/trees/N1":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binN1"}]}`,
		"/repos/so/sr/compare/O...N2": `{"status":"behind"}`,
		"/repos/so/sr/compare/N2...O": binFile,
		"/repos/so/sr/git/trees/N2":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binN2"}]}`,
	})

	assert.False(t, markBin(t, app, "O", "N1", "O", "N2"))
	f := app.bumpFile(app.prSubmodules["lib"], "lib/c.bin", false)
	assert.Equal(t, "binN1", f.GetSHA(), "after inversion the SHA is the new side's")
	assert.Equal(t, "binO", app.prSubmodules["lib"].OldSHAs["lib/c.bin"])
}

func TestSetFileViewed_BinaryBumpWhoseOldCommitAdvancesUnrelated_MarkKept(t *testing.T) {
	app := binApp(t, map[string]string{
		"/repos/so/sr/compare/O1...N": `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binN"}]}`,
		"/repos/so/sr/git/trees/N":    `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binN"}]}`,
		"/repos/so/sr/git/trees/O1":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO"}]}`,
		"/repos/so/sr/compare/O2...N": `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binN"}]}`,
		"/repos/so/sr/git/trees/O2":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO"},{"path":"other.txt","type":"blob","sha":"x"}]}`,
	})

	assert.True(t, markBin(t, app, "O1", "N", "O2", "N"))
}

func TestSetFileViewed_BinaryBumpWhoseOldBlobChanges_MarkClears(t *testing.T) {
	app := binApp(t, map[string]string{
		"/repos/so/sr/compare/O1...N": `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binN"}]}`,
		"/repos/so/sr/git/trees/N":    `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binN"}]}`,
		"/repos/so/sr/git/trees/O1":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO1"}]}`,
		"/repos/so/sr/compare/O2...N": `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binN"}]}`,
		"/repos/so/sr/git/trees/O2":   `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO2"}]}`,
	})

	assert.False(t, markBin(t, app, "O1", "N", "O2", "N"))
}

// modeBump answers the bump O..to of so/sr changing binary c.bin from binO to binN, with c.bin's mode at to.
func modeBump(bump map[string]string, to, mode string) {
	bump["/repos/so/sr/compare/O..."+to] = `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binN"}]}`
	bump["/repos/so/sr/git/trees/O"] = `{"tree":[{"path":"c.bin","type":"blob","mode":"100644","sha":"binO"}]}`
	bump["/repos/so/sr/git/trees/"+to] = `{"tree":[{"path":"c.bin","type":"blob","mode":"` + mode + `","sha":"binN"}]}`
}

func TestSetFileViewed_BumpThatAlsoChangesTheFilesMode_MarkClears(t *testing.T) {
	bump := map[string]string{}
	modeBump(bump, "N1", "100644")
	modeBump(bump, "N2", "100755")
	app := binApp(t, bump)

	assert.False(t, markBin(t, app, "O", "N1", "O", "N2"))
}

func TestLoadSubViewed_ModeChangeMarkedThenTreeTruncated_KeepsTheMark(t *testing.T) {
	bump := map[string]string{}
	modeBump(bump, "N1", "100755")
	modeBump(bump, "N2", "100755")
	bump["/repos/so/sr/git/trees/N2"] = `{"truncated":true,"tree":[]}`
	app := binApp(t, bump)

	assert.False(t, markBin(t, app, "O", "N1", "O", "N2"), "without its mode the change can't be matched")
	s := app.loadSubmodule(nil, "lib", "O", "N2")
	app.prSubmodules["lib"] = s
	app.loadSubViewed()
	rows, err := app.listSubViewed()
	require.NoError(t, err)
	assert.Len(t, rows, 1, "a mark is kept while a mode it was made on is unknown")
}

func TestFingerprint_ModesThatDoNotChange_AddNothing(t *testing.T) {
	modified := &github.CommitFile{Filename: new("lib/a.txt"), Status: new("modified"), Patch: new(subPatch)}
	added := &github.CommitFile{Filename: new("lib/b.txt"), Status: new("added"), SHA: new("b1")}
	without := &prSubmodule{}
	with := func(a, b [2]string) *prSubmodule {
		return &prSubmodule{SubmoduleChanges: ghapi.SubmoduleChanges{Modes: map[string][2]string{"lib/a.txt": a, "lib/b.txt": b}}}
	}

	same := with([2]string{"100644", "100644"}, [2]string{"", "100644"})
	assert.Equal(t, without.fingerprint(modified), same.fingerprint(modified), "a mark stored without modes still matches")
	assert.Equal(t, without.fingerprint(added), same.fingerprint(added))
	unknown := with([2]string{"100644", ""}, [2]string{"", ""})
	assert.Equal(t, without.fingerprint(modified), unknown.fingerprint(modified), "an unknown mode counts as unchanged")
	changed := with([2]string{"100644", "100755"}, [2]string{"", "100755"})
	assert.NotEqual(t, without.fingerprint(modified), changed.fingerprint(modified))
	assert.NotEqual(t, without.fingerprint(added), changed.fingerprint(added), "an executable file added differs from a regular one")
	gitlink := with([2]string{}, [2]string{"", "160000"})
	assert.Equal(t, without.fingerprint(added), gitlink.fingerprint(added), "an added nested submodule's pointer keeps its mark")
}

func TestGetViewedFiles_ParentAndSubmoduleFileShareAPath_ReportsEachMarkOnItsOwnFile(t *testing.T) {
	app := addedSubApp(t)
	_, err := app.GetPRFiles()
	require.NoError(t, err)
	fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Variables map[string]any }
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		nodes := `[]`
		if req.Variables["repo"] == "r" {
			nodes = `[{"path":"lib/a.txt","viewerViewedState":"VIEWED"}]`
		}
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"files":{"nodes":` + nodes + `,"pageInfo":{"hasNextPage":false}}}}}}`))
	})
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, true)))

	got, err := app.GetViewedFiles()
	require.NoError(t, err)
	assert.Equal(t, []model.FileKeyDTO{{Submodule: "lib", Path: "lib/b.txt"}, {Path: "lib/a.txt"}}, got.Files)

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/a.txt", false, true)))
	require.NoError(t, viewedErr(app.SetFileViewed("", "lib/a.txt", false, false)))
	got, err = app.GetViewedFiles()
	require.NoError(t, err)
	assert.Equal(t, []model.FileKeyDTO{{Submodule: "lib", Path: "lib/a.txt"}, {Submodule: "lib", Path: "lib/b.txt"}}, got.Files)
}

func TestLoadSubViewed_MarksOnUnlistedFiles_DeletedExceptUnderFailedSubmodule(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	app.prSubmodules["lib2"] = &prSubmodule{path: "lib2", failed: true}
	s := app.prSubmodules["lib"]
	for path, fp := range map[string]string{"lib/b.txt": s.fingerprint(app.bumpFile(s, "lib/b.txt", false)), "lib/gone.txt": "x", "lib2/c.txt": "y"} {
		require.NoError(t, app.saveSubViewed(fileID{strings.Split(path, "/")[0], path, false}, fp))
	}

	app.loadSubViewed()

	rows, err := app.listSubViewed()
	require.NoError(t, err)
	var paths []string
	for _, r := range rows {
		paths = append(paths, r.Path)
	}
	assert.ElementsMatch(t, []string{"lib/b.txt", "lib2/c.txt"}, paths)
}

func TestLoadSubViewed_IncompleteListing_KeepsMarksOnChangedOrUnlistedFiles(t *testing.T) {
	for name, incomplete := range map[string]func(*prSubmodule){
		"compare cap hit":       func(s *prSubmodule) { s.Unavailable = "too many files" },
		"submodule unavailable": func(s *prSubmodule) { s.Unavailable = "no access" },
		"PR lookup unknown":     func(s *prSubmodule) { s.prUnknown = true },
		"tree truncated":        func(s *prSubmodule) { s.BlobsTruncated = true },
	} {
		t.Run(name, func(t *testing.T) {
			app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
			incomplete(app.prSubmodules["lib"])
			for _, path := range []string{"lib/b.txt", "lib/gone.txt"} {
				require.NoError(t, app.saveSubViewed(fileID{"lib", path, false}, "earlier"))
			}

			app.loadSubViewed()

			rows, err := app.listSubViewed()
			require.NoError(t, err)
			assert.Len(t, rows, 2)
			assert.False(t, app.prFileDTO(app.bumpFile(app.prSubmodules["lib"], "lib/b.txt", false)).Viewed, "a mark on another change still doesn't show")
		})
	}
}

func TestMigrateSubViewed_MarkOnAnotherChange_NotSentAndDeletedUnlessListingIncomplete(t *testing.T) {
	for name, tc := range map[string]struct {
		incomplete bool
		kept       bool
	}{
		"complete listing":   {false, false},
		"incomplete listing": {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			marked := 0
			fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
				marked++
				_, _ = w.Write([]byte(`{"data":{}}`))
			})
			app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
			s := app.prSubmodules["lib"]
			s.BlobsTruncated = tc.incomplete
			require.NoError(t, app.saveSubViewed(fileID{"lib", "lib/a.txt", false}, "earlier"))
			app.subViewed[fileID{"lib", "lib/a.txt", false}] = "earlier"

			app.migrateSubViewed(s)

			assert.Zero(t, marked, "a mark on another change is not sent to the PR")
			rows, err := app.listSubViewed()
			require.NoError(t, err)
			assert.Equal(t, tc.kept, len(rows) == 1)
			_, inCache := app.subViewed[fileID{"lib", "lib/a.txt", false}]
			assert.Equal(t, tc.kept, inCache)
		})
	}
}

func TestSetFileViewed_SubmodulePRCheckedOverAMinuteAgoAndClosed_KeepsTheMarkInGitura(t *testing.T) {
	var marks, checks int
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		marks++
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		checks++
		_, _ = w.Write([]byte(`{"state":"closed","head":{"sha":"new"}}`))
	})
	s := app.prSubmodules["lib"]
	f := app.bumpFile(s, "lib/a.txt", false)

	s.checkedAt = time.Now()
	rerouted, err := app.SetFileViewed("lib", "lib/a.txt", false, true)
	require.NoError(t, err)
	assert.False(t, rerouted)
	assert.Equal(t, []int{1, 0}, []int{marks, checks}, "a fresh check is trusted")

	s.checkedAt = time.Now().Add(-2 * time.Minute)
	rerouted, err = app.SetFileViewed("lib", "lib/a.txt", false, true)
	require.NoError(t, err)
	assert.True(t, rerouted, "the file list has to show the mark kept in gitura")
	assert.Equal(t, []int{1, 1}, []int{marks, checks})
	assert.Nil(t, s.pr)
	dto := app.prFileDTO(f)
	assert.True(t, dto.Viewed)
	assert.True(t, dto.ViewedLocal)
}

func TestSetFileViewed_FileMissingFromSubmodulePRFilesCheckedOverAMinuteAgo_RereadsThemAndMarksItOnGitHub(t *testing.T) {
	var marks, reads int
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		marks++
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/so/sr/pulls/5":
			_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"}}`))
		case "/repos/so/sr/pulls/5/files":
			reads++
			_, _ = w.Write([]byte(`[{"filename":"a.txt"},{"filename":"b.txt"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	s := app.prSubmodules["lib"]

	s.checkedAt = time.Now()
	rerouted, err := app.SetFileViewed("lib", "lib/b.txt", false, true)
	require.NoError(t, err)
	assert.False(t, rerouted)
	assert.Equal(t, []int{0, 0}, []int{marks, reads}, "a fresh file list is trusted")
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, false)))

	s.checkedAt = time.Now().Add(-2 * time.Minute)
	rerouted, err = app.SetFileViewed("lib", "lib/b.txt", false, true)
	require.NoError(t, err)
	assert.True(t, rerouted, "the file list has to show the mark on GitHub")
	assert.Equal(t, []int{1, 1}, []int{marks, reads})
	assert.Empty(t, app.subViewed, "nothing is kept in gitura")
}

func TestSetFileViewed_SubmodulePRRetargetedToIncludeAFileMarkedInGitura_MovesThatMarkToGitHub(t *testing.T) {
	var marks int
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		marks++
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/so/sr/pulls/5":
			_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"},"base":{"sha":"retargeted"}}`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt"},{"filename":"b.txt"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.viewedFiles = map[fileID]bool{}
	s := app.prSubmodules["lib"]
	s.checkedAt = time.Now()
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, true)))
	require.Contains(t, app.subViewed, fileID{"lib", "lib/b.txt", false})

	s.checkedAt = time.Now().Add(-2 * time.Minute)
	rerouted, err := app.SetFileViewed("lib", "lib/a.txt", false, true)
	require.NoError(t, err)

	assert.True(t, rerouted, "b.txt's row now shows its mark on GitHub")
	assert.Empty(t, app.subViewed)
	dto := app.prFileDTO(app.bumpFile(s, "lib/b.txt", false))
	assert.True(t, dto.Viewed)
	assert.False(t, dto.ViewedLocal)
	assert.Equal(t, 3, marks, "read the PR's marks, move b.txt's, mark a.txt")
}

func TestSetFileViewed_UnmarkOnSubmodulePRWithLeftoverGituraMark_DeletesTheStoredMark(t *testing.T) {
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"data":{}}`)) })
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	s := app.prSubmodules["lib"]
	s.checkedAt = time.Now()
	fp := s.fingerprint(app.bumpFile(s, "lib/a.txt", false))
	require.NoError(t, app.saveSubViewed(fileID{"lib", "lib/a.txt", false}, fp))
	app.subViewed[fileID{"lib", "lib/a.txt", false}] = fp

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/a.txt", false, false)))

	assert.Empty(t, app.subViewed)
	app.loadSubViewed()
	assert.Empty(t, app.subViewed, "the stored mark is gone, so it can't come back once the PR is")
}

func TestGetViewedFiles_SubmodulePRMarksReadFails_FlagsPointerAndRetriesAfterBackoff(t *testing.T) {
	subFails := true
	fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Variables map[string]any }
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		nodes := `[]`
		if req.Variables["repo"] == "sr" {
			if subFails {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			nodes = `[{"path":"a.txt","viewerViewedState":"VIEWED"}]`
		}
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"files":{"nodes":` + nodes + `,"pageInfo":{"hasNextPage":false}}}}}}`))
	})
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[{"number":5,"node_id":"PR_5","state":"open","head":{"sha":"new"}}]`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	viewedUnknown := func() bool {
		t.Helper()
		files, err := app.GetPRFiles()
		require.NoError(t, err)
		return files[0].SubmoduleViewedUnknown
	}

	got, err := app.GetViewedFiles()
	require.NoError(t, err)
	assert.Empty(t, got.Files)
	assert.Equal(t, []string{"lib"}, got.UnknownSubmodules, "the first read already reports the failure")
	assert.True(t, viewedUnknown())

	subFails = false
	assert.True(t, viewedUnknown(), "not retried within the backoff")
	app.prSubmodules["lib"].retryAt = time.Time{}
	got, err = app.GetViewedFiles()
	require.NoError(t, err)
	assert.Equal(t, []model.FileKeyDTO{{Submodule: "lib", Path: "lib/a.txt"}}, got.Files)
	assert.Empty(t, got.UnknownSubmodules)
	assert.False(t, viewedUnknown())
}

func TestLoadSubViewed_OuterSubmoduleFailsToLoad_KeepsNestedMarksUntilItLoadsAgain(t *testing.T) {
	var compareFails atomic.Bool
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			if compareFails.Load() {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"deps/core","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit cold\n+Subproject commit cnew"}]}`))
		case "/repos/so/sr/contents/deps/core":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/no/nr/tree/cnew"}`))
		case "/repos/no/nr/compare/cold...cnew":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"x.txt","status":"modified","patch":"@@ -1 +1 @@\n-p\n+q"}]}`))
		case "/repos/so/sr/commits/new/pulls", "/repos/no/nr/commits/cnew/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	_, err := app.GetPRFiles()
	require.NoError(t, err)
	require.NoError(t, viewedErr(app.SetFileViewed("lib/deps/core", "lib/deps/core/x.txt", false, true)))

	compareFails.Store(true)
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf, app.subChanges = nil, nil, nil, subChangesCache{}
	files, err := app.GetPRFiles()
	require.NoError(t, err)
	require.Len(t, files, 1)
	rows, err := app.listSubViewed()
	require.NoError(t, err)
	assert.Len(t, rows, 1, "a nested mark is kept while the submodule holding it can't be listed")

	compareFails.Store(false)
	app.prSubmodules["lib"].retryAt = time.Time{}
	files, err = app.GetPRFiles()
	require.NoError(t, err)
	viewed := map[string]bool{}
	for _, f := range files {
		viewed[f.Filename] = f.Viewed
	}
	assert.Equal(t, map[string]bool{"lib": false, "lib/deps/core": false, "lib/deps/core/x.txt": true}, viewed)
}

func TestLoadSubViewed_ParentFileListTruncated_KeepsMarksOfUnlistedSubmodules(t *testing.T) {
	for name, tc := range map[string]struct {
		listed int
		kept   []string
	}{
		"under the cap": {listed: 2, kept: nil},
		"at the cap":    {listed: prFileListCap, kept: []string{"gone/x.txt"}},
	} {
		t.Run(name, func(t *testing.T) {
			listing := make([]map[string]string, tc.listed)
			for i := range listing {
				listing[i] = map[string]string{"filename": fmt.Sprintf("f%d.txt", i), "status": "modified"}
			}
			app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/o/r/pulls/1/files" {
					w.WriteHeader(http.StatusTeapot)
					return
				}
				page, err := strconv.Atoi(cmp.Or(r.URL.Query().Get("page"), "1"))
				require.NoError(t, err)
				if end := min(page*100, len(listing)); end < len(listing) {
					w.Header().Set("Link", fmt.Sprintf(`<%s?page=%d>; rel="next"`, r.URL.Path, page+1))
					require.NoError(t, json.NewEncoder(w).Encode(listing[(page-1)*100:end]))
					return
				}
				require.NoError(t, json.NewEncoder(w).Encode(listing[(page-1)*100:]))
			})
			app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
			require.NoError(t, app.saveSubViewed(fileID{"gone", "gone/x.txt", false}, "fp"))

			_, err := app.GetPRFiles()
			require.NoError(t, err)

			rows, err := app.listSubViewed()
			require.NoError(t, err)
			var kept []string
			for _, r := range rows {
				kept = append(kept, r.Path)
			}
			assert.Equal(t, tc.kept, kept)
		})
	}
}

func TestSetFileViewed_SubmodulePRListsOnlyTheFileReplacingAPointer_PointerMarkKeptInGitura(t *testing.T) {
	marks := 0
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		marks++
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	app := twinApp(t, []*github.CommitFile{{Filename: new("vendor"), Patch: new(twinFilePatch)}})

	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/vendor", true, true)))

	assert.Zero(t, marks, "so/sr#5's mark on vendor is the file's")
	viewed := map[string][2]bool{}
	for _, f := range app.prFilesCache {
		dto := app.prFileDTO(f)
		viewed[dto.Status] = [2]bool{dto.Viewed, dto.ViewedLocal}
	}
	assert.Equal(t, map[string][2]bool{"submodule": {true, true}, "added": {false, false}}, viewed)
}

func TestFetchViewedOf_GraphQLRateLimited_WaitsUntilTheLimitLifts(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		_, _ = w.Write([]byte(`{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`))
	})
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	s := &prSubmodule{SubmoduleChanges: ghapi.SubmoduleChanges{Owner: "so", Repo: "sr"}, path: "lib", pr: &github.PullRequest{Number: new(5)}}

	app.fetchViewedOf(s)

	assert.True(t, s.viewedUnknown)
	assert.True(t, s.retryAt.Equal(reset), "retry at %v, want the reset %v", s.retryAt, reset)
}
