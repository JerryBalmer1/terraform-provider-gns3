package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// gns3_image and the gns3_image data source on a GNS3 3.x server, against
// fakeV3 (which words image answers as the fixtures under
// pkg/gns3/testdata/v3/images do). TestAccV3 runs them against 3.0.6 itself.

const (
	iosHeader = "\x7fELF\x01\x02\x01"
	iouHeader = "\x7fELF\x01\x01\x01"
)

func TestV3ImageResource(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	resource.UnitTest(t, imageTestCase(t, env))
	// create and the md5sum change upload; the md5sum change deletes the old
	// file first; destroy deletes the last one.
	if up, del, held := f.imageCount(); up != 2 || del != 2 || held != 0 {
		t.Errorf("uploads %d, deletes %d, images held %d; want 2, 2, 0", up, del, held)
	}
}

func TestV3ImageResourceSourceURL(t *testing.T) {
	resource.UnitTest(t, imageURLTestCase(t, newFakeV3(t).env(t)))
}

func TestV3ImageResourceAdoptsExistingFile(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	content := "terraform-provider-gns3 adopted image"
	f.putImage("a.img", []byte(content))
	f.putImage("b.img", []byte(content))
	// Adopted but not uploaded; a ELF header of another type is refused even then.
	f.putImage("c.img", []byte(iosHeader+"ios"))
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: env.providerBlock + fmt.Sprintf(`
resource "gns3_image" "with_md5" {
  emulator   = "qemu"
  filename   = "a.img"
  source_url = "http://127.0.0.1:1/never-fetched.img"
  md5sum     = %q
}

resource "gns3_image" "same_content" {
  emulator    = "qemu"
  filename    = "b.img"
  source_path = %q
}
`, md5Hex(content), writeTempImage(t, content)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_image.with_md5", "md5sum", md5Hex(content)),
					resource.TestCheckResourceAttr("gns3_image.same_content", "md5sum", md5Hex(content)),
					resource.TestCheckResourceAttr("gns3_image.same_content", "path", "/root/GNS3/images/QEMU/b.img"),
					func(*terraform.State) error {
						if up, _, _ := f.imageCount(); up != 0 {
							return fmt.Errorf("%d uploads, want 0", up)
						}
						return nil
					},
				),
			},
			{
				Config: env.providerBlock + fmt.Sprintf(`
resource "gns3_image" "wrong_type" {
  emulator   = "qemu"
  filename   = "c.img"
  source_url = "http://127.0.0.1:1/never-fetched.img"
  md5sum     = %q
}
`, md5Hex(iosHeader+"ios")),
				ExpectError: wrapped(`emulator is "qemu", which stores "qemu" images, but the GNS3 3.x server detected the type of "c.img"`),
			},
		},
	})
}

// A different file of the same name is never overwritten, and no upload is sent
// (a 3.x server would answer it with a 500).
func TestV3ImageResourceRefusesToOverwrite(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	f.putImage("taken.img", []byte("somebody else's image"))
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config:      env.providerBlock + imageConfig("taken.img", writeTempImage(t, "my image content"), ""),
			ExpectError: wrapped(`already has an image "taken.img" (/root/GNS3/images/QEMU/taken.img) with MD5 ` + md5Hex("somebody else's image")),
		}},
	})
	if up, _, _ := f.imageCount(); up != 0 {
		t.Errorf("%d uploads, want 0", up)
	}
}

// emulator that disagrees with the type the server detects fails, names both,
// and the file just uploaded is deleted again.
func TestV3ImageResourceEmulatorMustMatchTheDetectedType(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	ios := writeTempImage(t, iosHeader+"c7200")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config:      env.providerBlock + imageConfig("c7200.bin", ios, ""), // emulator = "qemu"
				ExpectError: wrapped(`emulator is "qemu", which stores "qemu" images, but the GNS3 3.x server detected the type of "c7200.bin"`),
			},
			{
				// The same file as a dynamips image is what the server detected.
				Config: env.providerBlock + fmt.Sprintf(`
resource "gns3_image" "test" {
  emulator    = "dynamips"
  filename    = "c7200.bin"
  source_path = %q
}
`, ios),
				Check: resource.TestCheckResourceAttr("gns3_image.test", "path", "/root/GNS3/images/IOS/c7200.bin"),
			},
		},
	})
	if up, del, held := f.imageCount(); up != 2 || del != 2 || held != 0 {
		t.Errorf("uploads %d, deletes %d, held %d; want 2 uploads, 2 deletes (the wrong-type upload and the destroy), 0 held", up, del, held)
	}
}

// Destroy of an image a template uses is the server's 409, with its template list.
func TestV3ImageResourceDestroyRefusedWhileATemplateUsesIt(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	src := writeTempImage(t, "terraform-provider-gns3 in-use image")
	cfg := env.providerBlock + imageConfig("used.img", src, "")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(*terraform.State) error {
					f.mu.Lock()
					f.usedBy["used.img"] = []string{"tpl-a", "tpl-b"}
					f.mu.Unlock()
					return nil
				},
			},
			{
				Config:      env.providerBlock,
				Destroy:     false,
				ExpectError: wrapped("Image 'used.img' is used by one or more templates: tpl-a, tpl-b"),
			},
			{
				PreConfig: func() {
					f.mu.Lock()
					delete(f.usedBy, "used.img")
					f.mu.Unlock()
				},
				Config: env.providerBlock,
			},
		},
	})
	if _, _, held := f.imageCount(); held != 0 {
		t.Errorf("%d images held after the template stopped using it and the resource was removed", held)
	}
}

// An image removed on the server leaves state and is uploaded again; the same
// name in another folder is not the managed image.
func TestV3ImageResourceDriftAndSameNameElsewhere(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	content := "terraform-provider-gns3 drift image"
	src := writeTempImage(t, content)
	f.putImage("sub/drift.img", []byte("someone else's, in a subfolder")) // same file name, not at the top of QEMU
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: env.providerBlock + imageConfig("drift.img", src, md5Hex(content)),
				Check: func(*terraform.State) error {
					f.mu.Lock()
					f.images = f.images[:1] // only the subfolder file is left
					f.mu.Unlock()
					return nil
				},
				ExpectNonEmptyPlan: true,
			},
			{
				Config: env.providerBlock + imageConfig("drift.img", src, md5Hex(content)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("gns3_image.test", plancheck.ResourceActionCreate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
	// The subfolder file was never touched.
	if !f.hasImage("/root/GNS3/images/sub/drift.img") {
		t.Error("the image in the subfolder was removed")
	}
}

func TestV3ImageDataSource(t *testing.T) {
	resource.UnitTest(t, imageDataSourceTestCase(t, newFakeV3(t).env(t)))
}

func TestV3ImageDataSourceCases(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	f.putImage("vyos.iso", []byte("not really an ISO"))
	f.putImage("c7200.bin", []byte(iosHeader+"ios"))
	f.putImage("twin.img", []byte("twin in QEMU"))
	f.putImage("sub/twin.img", []byte("twin in sub"))
	ds := func(emulator, filename string) string {
		return env.providerBlock + fmt.Sprintf("data \"gns3_image\" \"x\" {\n  emulator = %q\n  filename = %q\n}\n", emulator, filename)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: ds("qemu", "vyos.iso"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gns3_image.x", "compute_id", "local"),
					resource.TestCheckResourceAttr("data.gns3_image.x", "path", "/root/GNS3/images/QEMU/vyos.iso"),
					resource.TestCheckResourceAttr("data.gns3_image.x", "md5sum", md5Hex("not really an ISO")),
					resource.TestCheckResourceAttr("data.gns3_image.x", "filesize", "17"),
				),
			},
			{
				// dynamips images are "ios" on the server.
				Config: ds("dynamips", "c7200.bin"),
				Check:  resource.TestCheckResourceAttr("data.gns3_image.x", "path", "/root/GNS3/images/IOS/c7200.bin"),
			},
			{
				Config:      ds("qemu", "c7200.bin"),
				ExpectError: wrapped(`emulator is "qemu", which stores "qemu" images, but the GNS3 3.x server detected the type of "c7200.bin"`),
			},
			{
				Config:      ds("qemu", "nothing.img"),
				ExpectError: regexp.MustCompile(`(?s)GNS3 image not found.*The GNS3 3.x server has no image named\s+"nothing.img"`),
			},
			{
				// A name in two folders: the server answers a bare-name read with a 500.
				Config:      ds("qemu", "twin.img"),
				ExpectError: wrapped(`is not unique`),
			},
		},
	})
}
