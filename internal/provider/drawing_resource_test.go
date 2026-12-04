package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

const drawingSVG = `<svg height="60" width="200"><rect width="200" height="60" style="fill:none;stroke:black" /><text x="10" y="35">Core</text></svg>`

// drawingConfig: a project and one drawing; extra is spliced into the drawing.
func drawingConfig(project, svg, extra string) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_drawing" "test" {
  project_id = gns3_project.test.project_id
  svg        = %s
%s
}
`, project, svg, extra)
}

// drawingIDs remembers the IDs a test needs outside Terraform.
type drawingIDs struct{ project, drawing string }

func (d *drawingIDs) record(s *terraform.State) error {
	d.project = s.RootModule().Resources["gns3_drawing.test"].Primary.Attributes["project_id"]
	d.drawing = s.RootModule().Resources["gns3_drawing.test"].Primary.Attributes["drawing_id"]
	return nil
}

// checkServer compares the drawing on the server with want.
func (d *drawingIDs) checkServer(env testEnv, want gns3.Drawing) resource.TestCheckFunc {
	return func(*terraform.State) error {
		got, err := env.client.GetDrawing(context.Background(), d.project, d.drawing)
		if err != nil {
			return err
		}
		want.DrawingID, want.ProjectID = d.drawing, d.project
		if *got != want {
			return fmt.Errorf("drawing on the server is %+v, want %+v", *got, want)
		}
		return nil
	}
}

func drawingTestCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-drawing")
	const addr = "gns3_drawing.test"
	ids := &drawingIDs{}
	const richSVG = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\" height='40' width='120'>\n  <text x=\"5\" y=\"20\">A &amp; B</text>\n</svg>\n"
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_drawing"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				// Only the svg: the server's defaults apply.
				Config: env.providerBlock + drawingConfig(project, fmt.Sprintf("%q", drawingSVG), ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					ids.record,
					resource.TestCheckResourceAttr(addr, "svg", drawingSVG),
					resource.TestCheckResourceAttr(addr, "x", "0"),
					resource.TestCheckResourceAttr(addr, "y", "0"),
					resource.TestCheckResourceAttr(addr, "z", "2"),
					resource.TestCheckResourceAttr(addr, "rotation", "0"),
					resource.TestCheckResourceAttr(addr, "locked", "false"),
					resource.TestCheckResourceAttrSet(addr, "drawing_id"),
				),
			},
			{
				// Every field changes in place, the svg with an XML declaration,
				// newlines, single quotes and an entity: it comes back byte for byte.
				Config: env.providerBlock + drawingConfig(project, "<<EOT\n"+richSVG+"EOT", "  x = -50\n  y = 40\n  z = 5\n  rotation = 90\n"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "svg", richSVG),
					ids.checkServer(env, gns3.Drawing{SVG: richSVG, X: -50, Y: 40, Z: 5, Rotation: 90}),
				),
			},
			{
				// Changed behind Terraform's back: the plan puts it back.
				PreConfig: func() {
					x := int64(300)
					if _, err := env.client.UpdateDrawing(context.Background(), ids.project, ids.drawing, gns3.DrawingRequest{X: &x}); err != nil {
						t.Fatal(err)
					}
				},
				Config: env.providerBlock + drawingConfig(project, "<<EOT\n"+richSVG+"EOT", "  x = -50\n  y = 40\n  z = 5\n  rotation = 90\n"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				Check: ids.checkServer(env, gns3.Drawing{SVG: richSVG, X: -50, Y: 40, Z: 5, Rotation: 90}),
			},
			{
				// Locked, and left locked: the destroy at the end has to unlock it.
				Config: env.providerBlock + drawingConfig(project, fmt.Sprintf("%q", drawingSVG), "  locked = true\n"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "locked", "true"),
					ids.checkServer(env, gns3.Drawing{SVG: drawingSVG, Z: 2, Locked: true}),
				),
			},
			{
				ResourceName:                         addr,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    attrFromState(addr, "project_id", "drawing_id"),
				ImportStateVerifyIdentifierAttribute: "drawing_id",
			},
		},
	}
}

func TestDrawingResource(t *testing.T)    { resource.UnitTest(t, drawingTestCase(t, unitEnv(t))) }
func TestAccDrawingResource(t *testing.T) { resource.Test(t, drawingTestCase(t, accEnv(t))) }

// drawingIdentityTestCase: the identity is {project_id, drawing_id}, and the
// drawing imports by identity and by ID in an import block.
func drawingIdentityTestCase(env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-drawing-id")
	cfg := env.providerBlock + drawingConfig(project, fmt.Sprintf("%q", drawingSVG), "")
	const addr = "gns3_drawing.test"
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_drawing"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{"project_id": knownvalue.NotNull(), "drawing_id": knownvalue.NotNull()}),
					statecheck.ExpectIdentityValueMatchesState(addr, tfjsonpath.New("project_id")),
					statecheck.ExpectIdentityValueMatchesState(addr, tfjsonpath.New("drawing_id")),
				},
			},
			{Config: cfg, ResourceName: addr, ImportState: true, ImportStateKind: resource.ImportBlockWithResourceIdentity},
			{
				Config: cfg, ResourceName: addr, ImportState: true, ImportStateKind: resource.ImportBlockWithID,
				ImportStateIdFunc: attrFromState(addr, "project_id", "drawing_id"),
			},
		},
	}
}

func TestDrawingIdentity(t *testing.T)    { resource.UnitTest(t, drawingIdentityTestCase(unitEnv(t))) }
func TestAccDrawingIdentity(t *testing.T) { resource.Test(t, drawingIdentityTestCase(accEnv(t))) }

// drawingValidationTestCase: a value that is not SVG is refused at plan time,
// a value unknown until apply is not, and rotation is range checked.
func drawingValidationTestCase(env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-drawing-val")
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_drawing"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config:      env.providerBlock + drawingConfig(project, `"not svg"`, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)svg is not SVG.*starts\s+with\s+text.*<svg></svg>`),
			},
			{
				Config:      env.providerBlock + drawingConfig(project, `"<html><body/></html>"`, ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`root\s+element\s+is\s+<html>`),
			},
			{
				Config:      env.providerBlock + drawingConfig(project, fmt.Sprintf("%q", drawingSVG), "  rotation = 400\n"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)rotation.*between\s+0\s+and\s+360`),
			},
			{
				// Unknown at plan time (terraform_data.output is only known after
				// create): the check is skipped and the real value is applied.
				Config: env.providerBlock + `
resource "terraform_data" "svg" {
  input = "<svg><circle r=\"5\"/></svg>"
}
` + drawingConfig(project, "terraform_data.svg.output", ""),
				Check: resource.TestCheckResourceAttr("gns3_drawing.test", "svg", `<svg><circle r="5"/></svg>`),
			},
		},
	}
}

func TestDrawingValidation(t *testing.T)    { resource.UnitTest(t, drawingValidationTestCase(unitEnv(t))) }
func TestAccDrawingValidation(t *testing.T) { resource.Test(t, drawingValidationTestCase(accEnv(t))) }

// TestCheckSVG covers the loose check directly.
func TestCheckSVG(t *testing.T) {
	ok := []string{
		`<svg></svg>`,
		"  \n<svg/>",
		"<?xml version=\"1.0\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>",
		"<!-- a box -->\n<svg width='1'><g/></svg>",
		"<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\">\n<svg/>",
		`<svg width=100 height=20><text>unquoted attribute, loose</text></svg>`,
		`<svg><text>&nbsp;</text>`, // not closed: only the root is checked
	}
	for _, s := range ok {
		if why := checkSVG(s); why != "" {
			t.Errorf("checkSVG(%q) = %q, want ok", s, why)
		}
	}
	bad := map[string]string{
		"":                        "no svg element",
		"not svg":                 "starts with text",
		"<html></html>":           "root element is <html>",
		"<svgx/>":                 "root element is <svgx>",
		"text <svg></svg>":        "starts with text",
		"<?xml version=\"1.0\"?>": "no svg element",
	}
	for s, want := range bad {
		if why := checkSVG(s); why == "" || !regexp.MustCompile(want).MatchString(why) {
			t.Errorf("checkSVG(%q) = %q, want a reason matching %q", s, why, want)
		}
	}
}

// drawingClosedProjectCase: a closed project hides its drawings behind 403;
// with open_closed_projects (the default) a refresh opens it and plans clean.
func drawingClosedProjectCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-drawing-closed")
	cp := &closedProject{env: env}
	cfg := env.providerBlock + drawingConfig(project, fmt.Sprintf("%q", drawingSVG), "")
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_drawing"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{Config: cfg, Check: cp.remember},
			{
				PreConfig:        cp.close(t),
				Config:           cfg,
				ConfigPlanChecks: emptyPlan,
				Check:            resource.ComposeAggregateTestCheckFunc(cp.checkStatus("opened"), cp.checkOpens(1)),
			},
		},
	}
}

func TestDrawingClosedProject(t *testing.T) {
	resource.UnitTest(t, drawingClosedProjectCase(t, unitEnv(t)))
}
func TestAccDrawingClosedProject(t *testing.T) {
	resource.Test(t, drawingClosedProjectCase(t, accEnv(t)))
}
