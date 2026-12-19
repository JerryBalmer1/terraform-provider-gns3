package gns3

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These tests replay fixtures recorded from GNS3 3.0.6 (pkg/gns3/testdata/v3/images,
// docs/api-drift-v3.md, "Images") against the v3 client.

func TestV3ListImagesMapsFields(t *testing.T) {
	got, err := replayV3(t, "v3/images/list").ListImages(context.Background(), "local", "")
	if err != nil {
		t.Fatal(err)
	}
	want := loadFixture(t, "v3/images/list")
	if !strings.HasPrefix(want.Request.Path, "/v3/images") || len(got) == 0 {
		t.Fatalf("got %d images", len(got))
	}
	first := got[0]
	// v3: checksum is md5sum, image_size is filesize, path is absolute.
	if first.Filename != "empty1T.qcow2" || first.Path != "/root/GNS3/images/QEMU/empty1T.qcow2" ||
		first.MD5Sum != "34997a22f618827aaa62bcfd5b8ce2bb" || first.Filesize != 212992 || first.ImageType != "qemu" {
		t.Errorf("first image = %+v", first)
	}
}

func TestV3ListImagesFiltersByEmulator(t *testing.T) {
	// dynamips images are image_type "ios"; computeID is not sent.
	got, err := replayV3(t, "v3/images/list_ios").ListImages(context.Background(), "vm", "dynamips")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("no images")
	}
	for _, i := range got {
		if i.ImageType != "ios" {
			t.Errorf("%+v is not an ios image", i)
		}
	}
}

func TestV3ListImagesRejectsOtherChecksumAlgorithms(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"filename":"a.img","path":"/root/GNS3/images/QEMU/a.img","image_type":"qemu","image_size":1,"checksum":"abc","checksum_algorithm":"sha256"}]`))
	}))
	defer srv.Close()
	_, err := NewV3(cfgFor(t, srv)).ListImages(context.Background(), "local", "qemu")
	if err == nil || !strings.Contains(err.Error(), `"sha256" checksum`) {
		t.Fatalf("err = %v, want a refusal that names the sha256 checksum", err)
	}
}

func TestV3GetImage(t *testing.T) {
	ctx := context.Background()
	t.Run("by file name", func(t *testing.T) {
		img, err := replayV3(t, "v3/images/get").GetImage(ctx, "tf-probe-dummy.img")
		if err != nil {
			t.Fatal(err)
		}
		want := Image{Filename: "tf-probe-dummy.img", Path: "/root/GNS3/images/QEMU/tf-probe-dummy.img", MD5Sum: "50e845bfe6c70fee663ab5500fd0c411", Filesize: 64, ImageType: "qemu"}
		if *img != want {
			t.Errorf("got %+v, want %+v", *img, want)
		}
	})
	t.Run("by absolute path", func(t *testing.T) {
		// The request path is /v3/images//root/...: the leading slash stays.
		img, err := replayV3(t, "v3/images/get_by_absolute_path").GetImage(ctx, "/root/GNS3/images/QEMU/tf-probe-s.img")
		if err != nil || img.Path != "/root/GNS3/images/QEMU/tf-probe-s.img" {
			t.Fatalf("got %+v, %v", img, err)
		}
	})
	t.Run("types", func(t *testing.T) {
		ios, err := replayV3(t, "v3/images/get_ios").GetImage(ctx, "tf-probe-ios.bin")
		if err != nil || ios.ImageType != "ios" {
			t.Fatalf("ios: %+v, %v", ios, err)
		}
		iou, err := replayV3(t, "v3/images/get_iou").GetImage(ctx, "tf-probe-iou.bin")
		if err != nil || iou.ImageType != "iou" {
			t.Fatalf("iou: %+v, %v", iou, err)
		}
	})
	t.Run("missing is 404", func(t *testing.T) {
		_, err := replayV3(t, "v3/images/get_missing_404").GetImage(ctx, loadFixture(t, "v3/images/get_missing_404").Request.Path[len("/v3/images/"):])
		if !IsNotFound(err) {
			t.Fatalf("err = %v, want not found", err)
		}
	})
	t.Run("a name in two folders is a 500", func(t *testing.T) {
		_, err := replayV3(t, "v3/images/get_ambiguous_500").GetImage(ctx, "tf-probe-s.img")
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 500 {
			t.Fatalf("err = %v, want a 500", err)
		}
	})
}

func TestV3DeleteImage(t *testing.T) {
	ctx := context.Background()
	if err := replayV3(t, "v3/images/delete").DeleteImage(ctx, "sub/tf-probe-sub.img"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if err := replayV3(t, "v3/images/delete_by_absolute_path").DeleteImage(ctx, "/root/GNS3/images/QEMU/tf-probe-s.img"); err != nil {
		t.Errorf("delete by absolute path: %v", err)
	}
	if err := replayV3(t, "v3/images/delete_sub2").DeleteImage(ctx, "sub2/tf-probe-s.img"); err != nil {
		t.Errorf("delete in a subfolder: %v", err)
	}
	if err := replayV3(t, "v3/images/delete_again_404").DeleteImage(ctx, "sub/tf-probe-sub.img"); !IsNotFound(err) {
		t.Errorf("second delete: %v, want not found", err)
	}
	t.Run("an image a template uses is a 409 that names the templates", func(t *testing.T) {
		err := replayV3(t, "v3/images/delete_in_use").DeleteImage(ctx, "tf-probe-dummy.img")
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 409 || !strings.Contains(err.Error(), "used by one or more templates: tf-probe-qimg") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("an ambiguous name is a 400", func(t *testing.T) {
		err := replayV3(t, "v3/images/delete_ambiguous_400").DeleteImage(ctx, "tf-probe-s.img")
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 400 || !strings.Contains(err.Error(), "absolute path") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestV3UploadImage(t *testing.T) {
	ctx := context.Background()
	body := func(fixture string) *strings.Reader { return strings.NewReader(*loadFixture(t, fixture).Request.Text) }
	for fixture, name := range map[string]string{
		"v3/images/upload_qemu":      "tf-probe-q.img",
		"v3/images/upload_ios":       "tf-probe-ios.bin",
		"v3/images/upload_iou":       "tf-probe-iou.bin",
		"v3/images/upload_subfolder": "sub/tf-probe-sub.img",
	} {
		// computeID and emulator are not sent; the body is the raw file.
		if err := replayV3(t, fixture).UploadImage(ctx, "vm", "dynamips", name, body(fixture)); err != nil {
			t.Errorf("%s: %v", fixture, err)
		}
	}
	// An upload over an existing name is a 500 (never sent by the provider).
	f := loadFixture(t, "v3/images/upload_again_500")
	err := replayV3(t, "v3/images/upload_again_500").UploadImage(ctx, "local", "qemu", "tf-probe-dummy.img", strings.NewReader(*f.Request.Text))
	var ae *APIError
	if !asAPIError(err, &ae) || ae.StatusCode != 500 {
		t.Errorf("upload over an existing name: err = %v, want HTTP 500", err)
	}
}

func TestV3DockerImagesStayRefused(t *testing.T) {
	_, err := NewV3(Config{Host: "127.0.0.1", Port: 1}).ListDockerImages(context.Background(), "local")
	if !IsNotOnV3(err) {
		t.Fatalf("err = %v, want the not-ported error", err)
	}
}

func TestV2HasNoGetOrDeleteImage(t *testing.T) {
	c := NewV2(Config{Host: "127.0.0.1", Port: 1})
	if _, err := c.GetImage(context.Background(), "x.img"); !IsNotOnV2(err) {
		t.Errorf("GetImage: %v", err)
	}
	if err := c.DeleteImage(context.Background(), "x.img"); !IsNotOnV2(err) {
		t.Errorf("DeleteImage: %v", err)
	}
}
