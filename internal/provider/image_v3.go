package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// What a GNS3 3.x server does with images, from docs/api-drift-v3.md ("Images")
// and the fixtures under pkg/gns3/testdata/v3/images:
//   - one image store for the controller: no compute, no emulator in any call;
//   - the type (qemu, ios, iou) is detected from the file's content and decides
//     the folder (images/QEMU, images/IOS, images/IOU);
//   - an upload over an existing name is answered 500, so it is never sent;
//   - GET and DELETE take the file name or the absolute path the server reported;
//     a bare name that exists in two folders is 500 on GET and 400 on DELETE.

// v3ImageTypes maps the emulator attribute to the image_type a 3.x server gives
// such a file, and v3ImageFolders to the folder under the images directory.
var (
	v3ImageTypes   = map[string]string{"qemu": "qemu", "iou": "iou", "dynamips": "ios"}
	v3ImageFolders = map[string]string{"qemu": "QEMU", "iou": "IOU", "ios": "IOS"}
)

// isV3 reports whether the server is a GNS3 3.x one. GetVersion makes the
// client detect the generation first.
func isV3(ctx context.Context, c gns3.Client, diags *diag.Diagnostics) bool {
	if _, err := c.GetVersion(ctx); err != nil {
		diags.AddError("Cannot reach the GNS3 server", err.Error())
		return false
	}
	return c.APIVersion() == "v3"
}

// v3TopLevel reports whether the image sits at the top of its type's folder,
// where an upload puts it (the 3.x counterpart of a v2 image whose path is its
// file name).
func v3TopLevel(img gns3.Image) bool {
	folder, ok := v3ImageFolders[img.ImageType]
	return ok && strings.HasSuffix(img.Path, "/"+folder+"/"+img.Filename)
}

// checkImageType fails when the type the server detected is not the one the
// emulator attribute names.
func checkImageType(img gns3.Image, emulator string) error {
	want := v3ImageTypes[emulator]
	if img.ImageType == want {
		return nil
	}
	return fmt.Errorf("emulator is %q, which stores %q images, but the GNS3 3.x server detected the type of %q (%s) as %q from the file's content",
		emulator, want, img.Filename, img.Path, img.ImageType)
}

// lookupImageV3 finds the image the provider manages under a file name: the one
// at the top of its type's folder. A nil image with a nil error means there is
// none. It reads GET /v3/images/{filename} and, when that is not a clean hit
// (a 500 or 400 for a name that exists in two folders, or a hit in a subfolder),
// the full list.
func lookupImageV3(ctx context.Context, c gns3.Client, filename string) (*gns3.Image, error) {
	img, err := c.GetImage(ctx, filename)
	if err == nil && v3TopLevel(*img) {
		return img, nil
	}
	if gns3.IsNotFound(err) {
		return nil, nil
	}
	var ae *gns3.APIError
	if err != nil && !(errors.As(err, &ae) && (ae.StatusCode == 500 || ae.StatusCode == 400)) {
		return nil, err
	}
	all, err := c.ListImages(ctx, "", "")
	if err != nil {
		return nil, err
	}
	for _, i := range all {
		if i.Filename == filename && v3TopLevel(i) {
			return &i, nil
		}
	}
	return nil, nil
}

// v3ImagePathOf is what a read or a delete of a managed image addresses: the
// absolute path the server reported, which stays unambiguous when the same file
// name exists in another folder; the file name when the path is not known.
func v3ImagePathOf(m imageResourceModel) string {
	if p := knownString(m.Path); p != nil && strings.HasPrefix(*p, "/") {
		return *p
	}
	return m.Filename.ValueString()
}

// uploadV3 stages the source, checks it against md5sum, and uploads it unless
// the server already has an image of that name: the same MD5 is adopted, another
// is refused.
func (r *imageResource) uploadV3(ctx context.Context, m imageResourceModel, want *string, existing *gns3.Image) (gns3.Image, error) {
	emulator, filename := m.Emulator.ValueString(), m.Filename.ValueString()
	src, err := stageImage(ctx, m)
	if err != nil {
		return gns3.Image{}, err
	}
	defer src.Close()
	if want != nil && src.md5 != *want {
		return gns3.Image{}, fmt.Errorf("MD5 mismatch: %s has MD5 %s, md5sum is %s. Nothing was uploaded", sourceName(m), src.md5, *want)
	}
	if existing != nil {
		if existing.MD5Sum != src.md5 {
			return gns3.Image{}, fmt.Errorf("the GNS3 server already has an image %q (%s) with MD5 %s, and %s has MD5 %s. "+
				"The provider does not overwrite a file it did not upload (a 3.x server answers an upload over an existing name with HTTP 500): "+
				"import it (terraform import ... %s/%s/%s), choose another filename, or delete the image on the server",
				filename, existing.Path, existing.MD5Sum, sourceName(m), src.md5, m.ComputeID.ValueString(), emulator, filename)
		}
		if err := checkImageType(*existing, emulator); err != nil {
			return gns3.Image{}, err
		}
		return *existing, nil
	}
	return r.putV3(ctx, m, src)
}

// putV3 uploads the staged file (the name must be free) and reads it back. When
// the server's detected type is not the emulator's, the file just uploaded is
// deleted again.
func (r *imageResource) putV3(ctx context.Context, m imageResourceModel, src *stagedImage) (gns3.Image, error) {
	emulator, filename := m.Emulator.ValueString(), m.Filename.ValueString()
	if err := r.client.UploadImage(ctx, m.ComputeID.ValueString(), emulator, filename, src.file); err != nil {
		return gns3.Image{}, err
	}
	img, err := lookupImageV3(ctx, r.client, filename)
	if err != nil {
		return gns3.Image{}, fmt.Errorf("reading %q back after the upload: %w", filename, err)
	}
	if img == nil {
		return gns3.Image{}, fmt.Errorf("the upload succeeded but the GNS3 3.x server has no image %q at the top of an image folder (GET /v3/images/%s)", filename, filename)
	}
	if img.MD5Sum != src.md5 {
		return gns3.Image{}, fmt.Errorf("after the upload the server reports MD5 %s for %q, but the uploaded file has MD5 %s", img.MD5Sum, filename, src.md5)
	}
	if err := checkImageType(*img, emulator); err != nil {
		if derr := r.client.DeleteImage(ctx, img.Path); derr != nil && !gns3.IsNotFound(derr) {
			return gns3.Image{}, fmt.Errorf("%w. The file was uploaded and could not be deleted again, delete it on the server: %v", err, derr)
		}
		return gns3.Image{}, fmt.Errorf("%w. The file that was uploaded has been deleted again", err)
	}
	return *img, nil
}

func (r *imageResource) createV3(ctx context.Context, plan imageResourceModel, resp *resource.CreateResponse) {
	want := knownString(plan.MD5Sum)
	existing, err := lookupImageV3(ctx, r.client, plan.Filename.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error looking up the GNS3 image", err.Error())
		return
	}
	var img gns3.Image
	if existing != nil && want != nil && existing.MD5Sum == *want {
		if err := checkImageType(*existing, plan.Emulator.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error adopting GNS3 image", err.Error())
			return
		}
		img = *existing // already there: adopt without reading the source
	} else if img, err = r.uploadV3(ctx, plan, want, existing); err != nil {
		resp.Diagnostics.AddError("Error uploading GNS3 image", err.Error())
		return
	}
	plan.fromAPI(img)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	setImageIdentity(ctx, resp.Identity, plan, &resp.Diagnostics)
}

func (r *imageResource) readV3(ctx context.Context, state imageResourceModel, resp *resource.ReadResponse) {
	var img *gns3.Image
	var err error
	if p := v3ImagePathOf(state); strings.HasPrefix(p, "/") {
		img, err = r.client.GetImage(ctx, p)
		if gns3.IsNotFound(err) {
			img, err = nil, nil
		}
	} else {
		img, err = lookupImageV3(ctx, r.client, state.Filename.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 image", err.Error())
		return
	}
	if img == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if err := checkImageType(*img, state.Emulator.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("emulator"), "GNS3 image is not of this emulator", err.Error())
		return
	}
	state.fromAPI(*img)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	setImageIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
}

// updateV3 replaces the file: a 3.x server refuses an upload over an existing
// name, so the old image is deleted first (404 is fine). A template that uses it
// makes the server answer 409 and nothing is changed.
func (r *imageResource) updateV3(ctx context.Context, plan, state imageResourceModel, want string, resp *resource.UpdateResponse) {
	src, err := stageImage(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error uploading GNS3 image", err.Error())
		return
	}
	defer src.Close()
	if src.md5 != want {
		resp.Diagnostics.AddAttributeError(path.Root("md5sum"), "Error uploading GNS3 image",
			fmt.Sprintf("MD5 mismatch: %s has MD5 %s, md5sum is %s. Nothing was uploaded; the file on the server is unchanged.",
				sourceName(plan), src.md5, want))
		return
	}
	if err := r.client.DeleteImage(ctx, v3ImagePathOf(state)); err != nil && !gns3.IsNotFound(err) {
		resp.Diagnostics.AddError("Error replacing GNS3 image",
			"A GNS3 3.x server refuses an upload over an existing name, so the old image must be deleted first, and that failed. Nothing was changed: "+err.Error())
		return
	}
	img, err := r.putV3(ctx, plan, src)
	if err != nil {
		resp.Diagnostics.AddError("Error uploading GNS3 image", "The old image was already deleted. "+err.Error())
		return
	}
	plan.fromAPI(img)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	setImageIdentity(ctx, resp.Identity, plan, &resp.Diagnostics)
}

func (r *imageResource) deleteV3(ctx context.Context, state imageResourceModel, resp *resource.DeleteResponse) {
	err := r.client.DeleteImage(ctx, v3ImagePathOf(state))
	if err != nil && !gns3.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting GNS3 image", err.Error())
	}
}
