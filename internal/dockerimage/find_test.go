package dockerimage

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFindRequiresTheExactRepositoryAndTag(t *testing.T) {
	for _, reference := range []string{"api:v1", "team/api:v1", "registry.example.com:5000/team/api:V1.2_release-4"} {
		t.Run(reference, func(t *testing.T) {
			client, callsFile, listing := fakeDocker(t, "")
			colon := strings.LastIndexByte(reference, ':')
			selected := testImage(reference[:colon], reference[colon+1:], 'a')
			writeImages(t, listing,
				testImage("other/api", selected.Tag, 'b'),
				testImage("team/api-extra", selected.Tag, 'c'),
				testImage(selected.Repository, selected.Tag+"0", 'd'),
				testImage("registry.example.com:5001/team/api", selected.Tag, 'e'),
				selected, selected,
			)
			image, found, err := client.Find(context.Background(), reference)
			if err != nil || !found || image != selected {
				t.Fatalf("reference=%q image=%+v found=%t error=%v", reference, image, found, err)
			}
			want := [][]string{{"image", "ls", "--all", "--no-trunc", "--format", "{{json .}}", "--filter", "reference=" + reference}}
			if calls := dockerCalls(t, callsFile); !reflect.DeepEqual(calls, want) {
				t.Fatalf("lookup invoked unexpected Docker commands: got=%q want=%q", calls, want)
			}
		})
	}
}

func TestFindDoesNotTreatBasenameTagPrefixOrDifferentNamespaceAsPresent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reference string
		images    []Image
	}{
		{"empty daemon", "api:v1", nil},
		{"same basename", "api:v1", []Image{testImage("team/api", "v1", 'a')}},
		{"different namespace", "team/api:v1", []Image{testImage("other/api", "v1", 'a')}},
		{"repository prefix", "team/api:v1", []Image{testImage("team/api-extra", "v1", 'a')}},
		{"tag prefix", "team/api:v1", []Image{testImage("team/api", "v10", 'a')}},
		{"tag case", "team/api:V1", []Image{testImage("team/api", "v1", 'a')}},
		{"different registry", "registry.example.com:5000/team/api:v1", []Image{testImage("registry.example.com:5001/team/api", "v1", 'a')}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, callsFile, listing := fakeDocker(t, "")
			writeImages(t, listing, tc.images...)
			image, found, err := client.Find(context.Background(), tc.reference)
			if err != nil || found || image != (Image{}) {
				t.Fatalf("nonmatching reference reused: image=%+v found=%t error=%v", image, found, err)
			}
			if calls := dockerCalls(t, callsFile); len(calls) != 1 || calls[0][1] != "ls" {
				t.Fatalf("read-only lookup invoked unexpected commands: %q", calls)
			}
		})
	}
}

func TestFindValidatesExplicitTagBeforeInvokingDocker(t *testing.T) {
	client, callsFile, _ := fakeDocker(t, "")
	for _, reference := range []string{"", "api", "api:", "registry.example.com:5000/team/api", "api:v*", "team//api:v1", "api:v1/v2", "api@sha256:" + strings.Repeat("a", 64), " api:v1"} {
		image, found, err := client.Find(context.Background(), reference)
		if err == nil || found || image != (Image{}) {
			t.Errorf("invalid reference %q was accepted: image=%+v found=%t error=%v", reference, image, found, err)
		}
	}
	if calls := dockerCalls(t, callsFile); len(calls) != 0 {
		t.Fatalf("invalid references invoked Docker: %q", calls)
	}
}

func TestFindRejectsMalformedOrAmbiguousListingWithoutPartialSuccess(t *testing.T) {
	selected := testImage("team/api", "v1", 'a')
	valid, _ := json.Marshal(selected)
	otherID, _ := json.Marshal(testImage("team/api", "v1", 'b'))
	for _, data := range []string{
		"invalid JSON\n",
		string(valid) + "\ninvalid later JSON\n",
		`{"Repository":"team/api","Tag":"v1","ID":"sha256:abc"}`,
		`{"Repository":"team/api","Tag":"v1"}`,
		string(valid) + "\n" + string(otherID) + "\n",
	} {
		client, callsFile, listing := fakeDocker(t, "")
		if err := os.WriteFile(listing, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		image, found, err := client.Find(context.Background(), selected.Reference())
		if err == nil || found || image != (Image{}) {
			t.Fatalf("bad listing returned a reusable image: image=%+v found=%t error=%v", image, found, err)
		}
		if !strings.Contains(err.Error(), selected.Reference()) {
			t.Fatalf("lookup error omitted its reference: %v", err)
		}
		if calls := dockerCalls(t, callsFile); len(calls) != 1 || calls[0][1] != "ls" {
			t.Fatalf("bad listing invoked extra Docker operations: %q", calls)
		}
	}
}

func TestFindUsesDefaultExecutableAndReturnsFullNormalizedID(t *testing.T) {
	client, callsFile, listing := fakeDocker(t, "")
	t.Setenv("PATH", filepath.Dir(client.Docker)+string(os.PathListSeparator)+os.Getenv("PATH"))
	selected := testImage("api", "v1", 'A')
	writeImages(t, listing, selected)
	image, found, err := (&Client{}).Find(context.Background(), selected.Reference())
	if err != nil || !found || image.ID != "sha256:"+strings.Repeat("a", 64) {
		t.Fatalf("default Docker lookup image=%+v found=%t error=%v", image, found, err)
	}
	if calls := dockerCalls(t, callsFile); len(calls) != 1 {
		t.Fatalf("default executable did not invoke the fake Docker exactly once: %q", calls)
	}
}

func TestFindPropagatesDockerFailureAndContextCauses(t *testing.T) {
	t.Run("daemon failure", func(t *testing.T) {
		client, _, _ := fakeDocker(t, "printf 'daemon unavailable\\n' >&2\nexit 13")
		image, found, err := client.Find(context.Background(), "team/api:v1")
		var exit *exec.ExitError
		if found || image != (Image{}) || !errors.As(err, &exit) || !strings.Contains(err.Error(), "daemon unavailable") || !strings.Contains(err.Error(), "team/api:v1") {
			t.Fatalf("Docker error was lost or treated as absence: image=%+v found=%t error=%v", image, found, err)
		}
	})
	t.Run("pre-canceled", func(t *testing.T) {
		client, callsFile, _ := fakeDocker(t, "")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		image, found, err := client.Find(ctx, "team/api:v1")
		if found || image != (Image{}) || !errors.Is(err, context.Canceled) || len(dockerCalls(t, callsFile)) != 0 {
			t.Fatalf("pre-canceled lookup image=%+v found=%t error=%v", image, found, err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		client, _, _ := fakeDocker(t, "exec sleep 10")
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		image, found, err := client.Find(ctx, "team/api:v1")
		if found || image != (Image{}) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("timeout was lost or treated as absence: image=%+v found=%t error=%v", image, found, err)
		}
	})
}
