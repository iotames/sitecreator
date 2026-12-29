// Package cdpcapture 用本机 Edge/Chrome（CDP）实现 browser.Capturer。
package cdpcapture

import (
	"context"
	"time"

	"github.com/iotames/sitecreator/lib/capture"
	"github.com/iotames/sitecreator/lib/quality/browser"
)

// Capturer 基于 capture.CaptureShot 采集页面证据。
type Capturer struct {
	BrowserExecutable string
	Proxy             string
	FullPage          bool
	WaitAfterLoad     time.Duration
}

// Capture 实现 browser.Capturer。
func (c Capturer) Capture(ctx context.Context, request browser.CaptureRequest) (browser.PageCapture, error) {
	timeout := request.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	result, err := capture.CaptureShot(ctx, capture.ShotOptions{
		URL:               request.URL,
		BrowserExecutable: c.BrowserExecutable,
		Proxy:             c.Proxy,
		ViewportWidth:     request.Viewport.Width,
		ViewportHeight:    request.Viewport.Height,
		DeviceScaleFactor: request.Viewport.DeviceScaleFactor,
		Mobile:            request.Viewport.Mobile,
		Locale:            request.Environment.Locale,
		Timezone:          request.Environment.Timezone,
		FullPage:          c.FullPage,
		Timeout:           timeout,
		WaitAfterLoad:     c.WaitAfterLoad,
	})
	if err != nil {
		return browser.PageCapture{}, err
	}
	facts := browser.PageFacts{
		Title: result.Facts.Title, MetaDescription: result.Facts.MetaDescription,
		Canonical: result.Facts.Canonical, H1Count: result.Facts.H1Count, Lang: result.Facts.Lang,
		StructuredData: append([]string(nil), result.Facts.StructuredData...),
	}
	for _, link := range result.Facts.Links {
		facts.Links = append(facts.Links, browser.LinkObservation{Href: link.Href, Text: link.Text, Internal: link.Internal})
	}
	for _, box := range result.Facts.Boxes {
		facts.Layout = append(facts.Layout, browser.LayoutBox{Selector: box.Selector, X: box.X, Y: box.Y, Width: box.Width, Height: box.Height})
	}
	return browser.PageCapture{
		URL: result.URL, FinalURL: result.FinalURL, Status: result.Status, Facts: facts,
		ScreenshotPNG: result.ScreenshotPNG, DOMHTML: result.DOMHTML,
		ConsoleErrors: result.ConsoleErrors, NetworkFailures: result.NetworkFailures,
		Timings: browser.PerformanceTimings{
			TTFBMs: result.Facts.Timings.TTFBMs, FCMPs: result.Facts.Timings.FCPMs,
			DCMMs: result.Facts.Timings.DCMMs, LoadMs: result.Facts.Timings.LoadMs,
		},
		BrowserVersion: result.BrowserVersion,
	}, nil
}
