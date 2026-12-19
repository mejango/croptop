package templates

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io/fs"
)

// Build599Digest identifies the template embedded in Croptop v0.13.26.
const Build599Digest = "1a22d6550e3b0957f76aaec575ecc2b82097f4b72080d0dae8b8660b294831ac"

// Build600Digest identifies the template embedded in Croptop 0.13.26-preview.600.
const Build600Digest = "f7f4d573691a5ea68e2b6a1a4f1f6207fdf91922fc45029106177ed872f54593"

// Build603Digest identifies the template embedded in Croptop v0.13.27.
const Build603Digest = "567ee579aa221457256cbebc2a53425c6d94bd4ae47fefaf87bc72d373168693"

// Build604Digest identifies the template embedded in Croptop v0.13.28 and v0.13.29.
const Build604Digest = "9adb5635d5f178cbd53f92cae76bd628daf47081073abe351575440dd1b2a323"

// Build605Digest identifies the template embedded in Croptop v0.13.30.
const Build605Digest = "7a966862231c54388e0c5d9526e72377163985713ec175d2a4916e8c1f59096a"

// Build606Digest identifies the template embedded in Croptop v0.13.31.
const Build606Digest = "dc73fbc921a2ef2a480021c9216b6733f77e6f94edf12751eaaed0e24355c84b"

// Build607Digest identifies the template embedded in Croptop v0.13.32 and v0.13.33.
const Build607Digest = "55d081049ddf10fdfed9ae18647b462593a7c276a0fd70cc5ed5f914aa18ff9d"

// Build608Digest identifies the bundled template of v0.13.34 through v0.13.38.
const Build608Digest = "4259657247a7c569138f5ab444af57a1bb4403748f28f8d23b53e008deac8f57"

// Build609Digest identifies the bundled template of v0.13.39.
const Build609Digest = "7b43f75938c3e4dfcc38c21aea6079cd0bae8f715bcc41b1344c86e36e3a89c4"

// Build610Digest identifies the bundled template of v0.13.40.
const Build610Digest = "d59693008a441b947dafb8383b27a8cff808c1dc116796bb1b2e4940d7ad8ac5"

// Build611Digest identifies the bundled template of v0.13.41 through v0.13.43.
const Build611Digest = "e43b05e2bcfd8a0ed0944768f18fa8d1a80a6cca42059e047fb21a3860826392"

// Each archive holds only the files that differ from the current bundled
// template; full source digests are pinned by the phone publisher tests.
//
//go:embed mobile-build599.zip
var released599 []byte

//go:embed mobile-build600.zip
var released600 []byte

//go:embed mobile-build603.zip
var released603 []byte

//go:embed mobile-build604.zip
var released604 []byte

//go:embed mobile-build605.zip
var released605 []byte

//go:embed mobile-build606.zip
var released606 []byte

//go:embed mobile-build607.zip
var released607 []byte

//go:embed mobile-build608.zip
var released608 []byte

//go:embed mobile-build609.zip
var released609 []byte

//go:embed mobile-build610.zip
var released610 []byte

//go:embed mobile-build611.zip
var released611 []byte

// Build599 reproduces the v0.13.26 bundled template for incremental phone
// posts that retain that release's existing pages and assets.
func Build599() (fs.FS, error) { return overlayFromZip(released599) }

// Build600 reproduces the preview.600 bundled template for incremental phone
// posts that retain that preview's existing pages and assets.
func Build600() (fs.FS, error) { return overlayFromZip(released600) }

// Build603 reproduces the v0.13.27 bundled template for incremental phone
// posts that retain that release's existing pages and assets.
func Build603() (fs.FS, error) { return overlayFromZip(released603) }

// Build604 reproduces the bundled template of v0.13.28 and v0.13.29 for
// incremental phone posts that retain those releases' existing pages and assets.
func Build604() (fs.FS, error) { return overlayFromZip(released604) }

// Build605 reproduces the v0.13.30 bundled template for incremental phone
// posts that retain that release's existing pages and assets.
func Build605() (fs.FS, error) { return overlayFromZip(released605) }

// Build606 reproduces the v0.13.31 bundled template for incremental phone
// posts that retain that release's existing pages and assets.
func Build606() (fs.FS, error) { return overlayFromZip(released606) }

// Build607 reproduces the bundled template of v0.13.32 and v0.13.33 for
// incremental phone posts that retain those releases' existing pages and assets.
func Build607() (fs.FS, error) { return overlayFromZip(released607) }

// Build608 retains the pre-search pages for incremental phone posts.
func Build608() (fs.FS, error) { return overlayFromZip(released608) }

// Build609 retains the original search pages for incremental phone posts.
func Build609() (fs.FS, error) { return overlayFromZip(released609) }

// Build610 retains the expanded search field for incremental phone posts.
func Build610() (fs.FS, error) { return overlayFromZip(released610) }

// Build611 retains the previous search toolbar for incremental phone posts.
func Build611() (fs.FS, error) { return overlayFromZip(released611) }

// Build614Digest identifies the bundled template of v0.13.46.
const Build614Digest = "8790b91fcfd20b722e089837b2491e0f07d6f14a50a434d4ab0745bfcafc843f"

//go:embed mobile-build614.zip
var released614 []byte

func Build614() (fs.FS, error) {
	base, err := Build615()
	if err != nil {
		return nil, err
	}
	return overlay(released614, base)
}

// Build615Digest identifies the bundled template of v0.13.47.
const Build615Digest = "b4cf9079ab09b2f1bb72dd26d00af77a43f02f7373abf2dd12c25a773050de47"

//go:embed mobile-build615.zip
var released615 []byte

func Build615() (fs.FS, error) {
	base, err := Build616()
	if err != nil {
		return nil, err
	}
	return overlay(released615, base)
}

// Build616Digest identifies the bundled template of v0.13.48.
const Build616Digest = "539990ee6bbae1a8e794e9479ed2f85a5ab0762f593d15d604eaa5f058499def"

//go:embed mobile-build616.zip
var released616 []byte

func Build616() (fs.FS, error) {
	base, err := Build617()
	if err != nil {
		return nil, err
	}
	return overlay(released616, base)
}

// Build617Digest identifies the bundled template of v0.13.49.
const Build617Digest = "3927b28af475e8812922dd3c9c00322a14c9146e73894cf10fef1c06134a7f05"

//go:embed mobile-build617.zip
var released617 []byte

func Build617() (fs.FS, error) {
	base, err := Build618()
	if err != nil {
		return nil, err
	}
	return overlay(released617, base)
}

// Build618Digest identifies the bundled template of v0.13.50.
const Build618Digest = "090a956281d4886cdaf0d52026dd1a7043461bfd29fa1de59d2559ba8d006f35"

//go:embed mobile-build618.zip
var released618 []byte

func Build618() (fs.FS, error) {
	base, err := Build619()
	if err != nil {
		return nil, err
	}
	return overlay(released618, base)
}

// Build619Digest identifies the bundled template of v0.13.51.
const Build619Digest = "a50b53b9aeb90e57c6d4b76886413c396efcf4e043b22039df3c102b5d2380ed"

//go:embed mobile-build619.zip
var released619 []byte

func Build619() (fs.FS, error) {
	base, err := Build620()
	if err != nil {
		return nil, err
	}
	return overlay(released619, base)
}

// Build620Digest identifies the bundled template of v0.13.52.
const Build620Digest = "55e5a44c68d3a3de2c29a34c167e8a656a369b9a801bffb2cb9cf0374efa1c4a"

//go:embed mobile-build620.zip
var released620 []byte

func Build620() (fs.FS, error) {
	base, err := Build621()
	if err != nil {
		return nil, err
	}
	return overlay(released620, base)
}

// Build621Digest identifies the bundled template of v0.13.53 and v0.13.54.
const Build621Digest = "30220239926bd9b2d22e5ea8a7f3dece59c4c79f39dafdf870981c0e3a933d93"

//go:embed mobile-build621.zip
var released621 []byte

func Build621() (fs.FS, error) {
	base, err := Build622()
	if err != nil {
		return nil, err
	}
	return overlay(released621, base)
}

// Build622Digest identifies the bundled template of v0.13.55.
const Build622Digest = "e06e1244ca29421c81961b430b7d7aa83fc738190a0abf7a1ec522ac4263a7a5"

//go:embed mobile-build622.zip
var released622 []byte

func Build622() (fs.FS, error) {
	base, err := Build623()
	if err != nil {
		return nil, err
	}
	return overlay(released622, base)
}

// Build623Digest identifies the bundled template of v0.13.56.
const Build623Digest = "51e684528dd94e020373c174c34ef76d50c6da6f5bb0ef8a52477c927a3e6d8d"

//go:embed mobile-build623.zip
var released623 []byte

func Build623() (fs.FS, error) {
	base, err := Build624()
	if err != nil {
		return nil, err
	}
	return overlay(released623, base)
}

// Build624Digest identifies the bundled template of v0.13.57.
const Build624Digest = "30220239926bd9b2d22e5ea8a7f3dece59c4c79f39dafdf870981c0e3a933d93"

//go:embed mobile-build624.zip
var released624 []byte

func Build624() (fs.FS, error) { return overlay(released624, FS) }

// Build613Digest identifies the bundled template of v0.13.45.
const Build613Digest = "884a19619b4d1d2be2dee7f424977974594d42cfc30f66f051e9a76c89fb7a7f"

//go:embed mobile-build613.zip
var released613 []byte

func Build613() (fs.FS, error) {
	base, err := Build614()
	if err != nil {
		return nil, err
	}
	return overlay(released613, base)
}

// Build612Digest identifies the bundled template of v0.13.44.
const Build612Digest = "01070f4397d0a867fd3728051eb4e034382c26716a16d4437f5498bea4118b2b"

//go:embed mobile-build612.zip
var released612 []byte

// Build612 retains the previous template for incremental phone posts.
func Build612() (fs.FS, error) {
	base, err := Build613()
	if err != nil {
		return nil, err
	}
	return overlay(released612, base)
}

// Earlier archives only record differences from the pre-613 bundle.
func overlayFromZip(archive []byte) (fs.FS, error) {
	base, err := Build612()
	if err != nil {
		return nil, err
	}
	return overlay(archive, base)
}

func overlay(archive []byte, base fs.FS) (fs.FS, error) {
	old, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	return templateOverlay{previous: old, base: base}, nil
}

type templateOverlay struct {
	previous *zip.Reader
	base     fs.FS
}

func (b templateOverlay) Open(name string) (fs.File, error) {
	// The zip contains only changed files. The current bundle supplies the
	// directory listings and the sources shared between releases.
	for _, file := range b.previous.File {
		if file.Name == name {
			return b.previous.Open(name)
		}
	}
	return b.base.Open(name)
}
