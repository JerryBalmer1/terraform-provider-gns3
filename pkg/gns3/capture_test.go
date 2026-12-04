package gns3

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	captureProject = "c3cb9a7c-7311-48ed-80b1-e217c9f5b4eb"
	captureLink    = "669c6c45-5db8-417d-9d6c-b7d7857a5c15"
)

func TestStartCapture(t *testing.T) {
	l, err := replay(t, "links/start_capture").StartCapture(context.Background(), captureProject, captureLink,
		CaptureStartRequest{CaptureFileName: "tf-fixture.pcap", DataLinkType: "DLT_EN10MB"})
	if err != nil {
		t.Fatal(err)
	}
	if !l.Capturing || l.CaptureFileName == nil || *l.CaptureFileName != "tf-fixture.pcap" ||
		l.CaptureComputeID == nil || *l.CaptureComputeID != "local" ||
		l.CaptureFilePath == nil || !strings.HasSuffix(*l.CaptureFilePath, "tf-fixture.pcap") {
		t.Fatalf("got %+v", l)
	}
}

func TestStartCaptureNoRunningDevice(t *testing.T) {
	_, err := replay(t, "links/start_capture_409").StartCapture(context.Background(), captureProject, captureLink,
		CaptureStartRequest{CaptureFileName: "tf-fixture.pcap", DataLinkType: "DLT_EN10MB"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || !strings.Contains(apiErr.Message, "no running device") {
		t.Fatalf("err = %v, want the 409 no running device", err)
	}
}

func TestGetLinkCapturing(t *testing.T) {
	l, err := replay(t, "links/get_capturing").GetLink(context.Background(), captureProject, captureLink)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Capturing || l.CaptureFileName == nil || *l.CaptureFileName != "tf-fixture.pcap" {
		t.Fatalf("got %+v", l)
	}
}

func TestStopCapture(t *testing.T) {
	l, err := replay(t, "links/stop_capture").StopCapture(context.Background(), captureProject, captureLink)
	if err != nil {
		t.Fatal(err)
	}
	// Stopped: not capturing, no compute, and the file name stays.
	if l.Capturing || l.CaptureComputeID != nil || l.CaptureFileName == nil || *l.CaptureFileName != "tf-fixture.pcap" {
		t.Fatalf("got %+v", l)
	}
}
