package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"debug/macho"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// MyGo signs the SHA-256 digest (legacy signature) and the domain-separated
// file statement (signature2, mandatory in MyGo 1.0) of each archive or delta.
type signedFile struct {
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	Signature  string `json:"signature"`
	Signature2 string `json:"signature2,omitempty"`
}

func updateFileStatement(app, kind, target, version, from string, digest []byte) []byte {
	return fmt.Appendf(nil, "mygo-update-file-2\napp %s\nkind %s\ntarget %s\nversion %s\nfrom %s\nsha256 %x\n", app, kind, target, version, from, digest)
}

type updateManifest struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	signedFile
	Deltas []struct {
		From string `json:"from"`
		signedFile
	} `json:"deltas,omitempty"`
}

func (opts releaseOptions) downloadURL(name string) string {
	u := opts.manifest.Updates
	if u.GitHub == "" {
		return strings.TrimSuffix(u.URL, "/") + "/" + url.PathEscape(name)
	}
	prefix := u.TagPrefix
	if prefix == "" {
		prefix = "v"
	}
	return "https://github.com/" + u.GitHub + "/releases/download/" + url.PathEscape(prefix+opts.version) + "/" + url.PathEscape(name)
}

func verifyUpdates(opts releaseOptions, staging string) error {
	for _, platform := range opts.targets {
		target := strings.ReplaceAll(platform, "/", "-")
		name := "update-" + target + ".json"
		raw, err := os.ReadFile(filepath.Join(staging, name))
		if errors.Is(err, os.ErrNotExist) && !opts.requireSigning {
			continue
		}
		if err != nil {
			return err
		}
		var manifest updateManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if manifest.Version != opts.version {
			return fmt.Errorf("%s: expected version %s, got %s", name, opts.version, manifest.Version)
		}
		public, err := base64.StdEncoding.DecodeString(strings.TrimSpace(opts.manifest.Updates.PublicKey))
		if err != nil || len(public) != ed25519.PublicKeySize {
			return errors.New("invalid updates.publicKey in mygo.json")
		}
		verify := func(filename, kind, from string, file signedFile) error {
			if filepath.Base(filename) != filename || file.URL != opts.downloadURL(filename) || !strings.HasPrefix(file.URL, "https://") {
				return fmt.Errorf("%s: invalid download URL for %s", name, filename)
			}
			digest, size, err := fileSHA256AndSize(filepath.Join(staging, filename))
			if err != nil {
				return err
			}
			if size <= 0 || size > 1<<30 || size != file.Size {
				return fmt.Errorf("%s: invalid size for %s", name, filename)
			}
			sig, err := base64.StdEncoding.DecodeString(file.Signature)
			if err != nil || !ed25519.Verify(public, digest, sig) {
				return fmt.Errorf("%s: invalid signature for %s", name, filename)
			}
			if file.Signature2 == "" {
				return fmt.Errorf("%s: missing signature2 for %s", name, filename)
			}
			sig2, err := base64.StdEncoding.DecodeString(file.Signature2)
			stmt := updateFileStatement(opts.manifest.Identifier, kind, target, opts.version, from, digest)
			if err != nil || !ed25519.Verify(public, stmt, sig2) {
				return fmt.Errorf("%s: invalid signature2 for %s", name, filename)
			}
			return nil
		}
		slug := resolveSlug(opts.manifest)
		suffix := opts.version + "-" + target
		if err := verify(slug+"-"+suffix+".tar.gz", "archive", "", manifest.signedFile); err != nil {
			return err
		}
		for _, delta := range manifest.Deltas {
			if err := verify(slug+"-"+delta.From+"-to-"+suffix+".delta", "delta", delta.From, delta.signedFile); err != nil {
				return err
			}
		}
	}
	return nil
}

func importMacOSRelease(opts releaseOptions, arch, staging, signingKey string) ([]string, error) {
	key, err := base64.StdEncoding.DecodeString(signingKey)
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid MyGo update signing key")
	}
	private := ed25519.NewKeyFromSeed(key[:ed25519.SeedSize])
	if !private.Equal(ed25519.PrivateKey(key)) || base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey)) != strings.TrimSpace(opts.manifest.Updates.PublicKey) {
		return nil, errors.New("signing key does not match updates.publicKey in mygo.json")
	}
	sums, err := os.ReadFile(filepath.Join(opts.macOSReleaseDir, "SHA256SUMS"))
	if err != nil {
		return nil, err
	}
	target := "darwin-" + arch
	base := resolveSlug(opts.manifest) + "-" + opts.version + "-" + target
	var files []string
	var manifest updateManifest
	for _, name := range []string{base + ".dmg", base + "-portable.zip", base + ".tar.gz"} {
		src, dst := filepath.Join(opts.macOSReleaseDir, name), filepath.Join(staging, name)
		info, err := os.Lstat(src)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("invalid macOS artifact %s", src)
		}
		if err := copyFile(src, dst, 0o644); err != nil {
			return nil, err
		}
		digest, size, err := fileSHA256AndSize(dst)
		if err != nil {
			return nil, err
		}
		if !strings.Contains("\n"+string(sums)+"\n", "\n"+hex.EncodeToString(digest)+"  "+name+"\n") {
			return nil, fmt.Errorf("%s does not match macOS SHA256SUMS", name)
		}
		files = append(files, dst)
		if strings.HasSuffix(name, ".tar.gz") {
			if err := validateMacArchive(dst, opts, arch); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			stmt := updateFileStatement(opts.manifest.Identifier, "archive", target, opts.version, "", digest)
			manifest = updateManifest{
				Version: opts.version,
				Date:    time.Now().UTC().Format(time.RFC3339),
				signedFile: signedFile{
					URL:        opts.downloadURL(name),
					Size:       size,
					Signature:  base64.StdEncoding.EncodeToString(ed25519.Sign(private, digest)),
					Signature2: base64.StdEncoding.EncodeToString(ed25519.Sign(private, stmt)),
				},
			}
		}
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(staging, "update-"+target+".json")
	if err := os.WriteFile(filename, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return append(files, filename), nil
}

// The macOS job runs codesign. Before signing the transferred archive locally,
// check the actual bundle identity, version, executable mode and CPU.
func validateMacArchive(filename string, opts releaseOptions, arch string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	bundle := opts.manifest.Name + ".app"
	contents := bundle + "/Contents/"
	var executable, plist, signature bool
	var total int64
	for {
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !fs.ValidPath(name) || (name != bundle && !strings.HasPrefix(name, bundle+"/")) {
			return fmt.Errorf("unexpected archive entry %q", name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeSymlink:
			if path.IsAbs(h.Linkname) || !strings.HasPrefix(path.Join(path.Dir(name), h.Linkname), bundle+"/") {
				return fmt.Errorf("invalid bundle link %q", name)
			}
			continue
		case tar.TypeReg:
			if h.Size > (8<<30)-total {
				return errors.New("bundle exceeds MyGo unpacked size limit")
			}
			total += h.Size
		default:
			return fmt.Errorf("unsupported archive entry %q", name)
		}
		switch name {
		case contents + "Info.plist":
			var info struct {
				Dict struct {
					Fields []struct {
						XMLName xml.Name
						Value   string `xml:",chardata"`
					} `xml:",any"`
				} `xml:"dict"`
			}
			if err := xml.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&info); err != nil {
				return err
			}
			values := map[string]string{}
			for i, field := range info.Dict.Fields {
				if i > 0 && field.XMLName.Local == "string" && info.Dict.Fields[i-1].XMLName.Local == "key" {
					values[info.Dict.Fields[i-1].Value] = field.Value
				}
			}
			plist = values["CFBundleIdentifier"] == opts.manifest.Identifier && values["CFBundleShortVersionString"] == opts.version && values["CFBundleExecutable"] == opts.manifest.Name
		case contents + "MacOS/" + opts.manifest.Name:
			var header [2]uint32
			if err := binary.Read(reader, binary.LittleEndian, &header); err != nil {
				return err
			}
			cpu := map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64}[arch]
			executable = h.Mode&0o111 != 0 && header[0] == macho.Magic64 && cpu != 0 && macho.Cpu(header[1]) == cpu
		case contents + "_CodeSignature/CodeResources":
			signature = h.Size > 0
		}
	}
	if !plist || !executable || !signature {
		return fmt.Errorf("expected signed %s %s for %s (plist=%t executable=%t signature=%t)", bundle, opts.version, arch, plist, executable, signature)
	}
	_, err = io.Copy(io.Discard, gz)
	return err
}
