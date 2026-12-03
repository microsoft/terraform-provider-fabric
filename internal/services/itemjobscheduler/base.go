// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package itemjobscheduler

import (
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
)

var ItemTypeInfo = tftypeinfo.TFTypeInfo{ //nolint:gochecknoglobals
	Name:           "Item Job Scheduler",
	Type:           "item_job_scheduler",
	Names:          "Item Job Schedulers",
	Types:          "item_job_schedulers",
	DocsURL:        "https://learn.microsoft.com/fabric/fundamentals/job-scheduler",
	IsPreview:      false,
	IsSPNSupported: true,
}

var AllowedJobTypesByItemType = map[string][]string{ //nolint:gochecknoglobals
	"copyjob":      {"Execute"},
	"dataflow":     {"Execute", "ApplyChanges"},
	"datapipeline": {"Execute"},
	"graphmodel":   {"RefreshGraph"},
	"lakehouse":    {"RefreshMaterializedLakeViews"},
}

// DefaultLocalTimeZoneID is the Windows time zone identifier used when the schedule configuration does not specify one.
const DefaultLocalTimeZoneID = "Central Standard Time"
