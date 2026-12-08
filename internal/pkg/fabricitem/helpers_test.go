// Copyright Microsoft Corporation 2026
// SPDX-License-Identifier: MPL-2.0

package fabricitem_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/assert"

	"github.com/microsoft/terraform-provider-fabric/internal/common"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/fabricitem"
	"github.com/microsoft/terraform-provider-fabric/internal/pkg/tftypeinfo"
	"github.com/microsoft/terraform-provider-fabric/internal/testhelp"
)

func TestUnit_IsPreviewMode_ItemIsPreview_ProviderPreviewModeDisabled(t *testing.T) {
	name := testhelp.RandomName()
	itemIsPreview := true
	providerPreviewMode := false

	diags := fabricitem.IsPreviewMode(name, itemIsPreview, providerPreviewMode)

	assert.Len(t, diags, 1)
	assert.Equal(t, diag.SeverityError, diags[0].Severity())
	assert.Equal(t, common.ErrorPreviewModeHeader, diags[0].Summary())
	assert.Equal(t, fmt.Sprintf(common.ErrorPreviewModeDetails, name), diags[0].Detail())
}

func TestUnit_IsPreviewMode_ItemIsPreview_ProviderPreviewModeEnabled(t *testing.T) {
	name := testhelp.RandomName()
	itemIsPreview := true
	providerPreviewMode := true

	diags := fabricitem.IsPreviewMode(name, itemIsPreview, providerPreviewMode)

	assert.Len(t, diags, 1)
	assert.Equal(t, diag.SeverityWarning, diags[0].Severity())
	assert.Equal(t, fmt.Sprintf(common.WarningPreviewModeHeader, name), diags[0].Summary())
	assert.Equal(t, fmt.Sprintf(common.WarningPreviewModeDetails, name), diags[0].Detail())
}

func TestUnit_IsPreviewMode_ItemIsNotPreview(t *testing.T) {
	name := testhelp.RandomName()
	itemIsPreview := false
	providerPreviewMode := false

	diags := fabricitem.IsPreviewMode(name, itemIsPreview, providerPreviewMode)

	assert.Empty(t, diags)
}

func TestUnit_MarkdownDescription_DeprecationMessage(t *testing.T) {
	t.Parallel()

	deprecationMsg := "This item is deprecated and will be removed in a future major version."
	typeInfo := tftypeinfo.TFTypeInfo{
		Name:               "Example Item",
		Names:              "Example Items",
		DocsURL:            "https://learn.microsoft.com/fabric/example",
		IsPreview:          true,
		IsSPNSupported:     false,
		DeprecationMessage: deprecationMsg,
	}

	resourceMD := fabricitem.NewResourceMarkdownDescription(typeInfo, false)
	assert.Contains(t, resourceMD, fmt.Sprintf(fabricitem.DeprecatedResource, deprecationMsg))

	dataSourceMD := fabricitem.NewDataSourceMarkdownDescription(typeInfo, false)
	assert.Contains(t, dataSourceMD, fmt.Sprintf(fabricitem.DeprecatedDataSource, deprecationMsg))

	dataSourcesMD := fabricitem.NewDataSourceMarkdownDescription(typeInfo, true)
	assert.Contains(t, dataSourcesMD, fmt.Sprintf(fabricitem.DeprecatedDataSource, deprecationMsg))

	ephemeralMD := fabricitem.NewEphemeralResourceMarkdownDescription(typeInfo, false)
	assert.Contains(t, ephemeralMD, fmt.Sprintf(fabricitem.DeprecatedEphemeralResource, deprecationMsg))

	typeInfo.DeprecationMessage = ""
	assert.NotContains(t, fabricitem.NewResourceMarkdownDescription(typeInfo, false), "**deprecated**")
	assert.NotContains(t, fabricitem.NewDataSourceMarkdownDescription(typeInfo, false), "**deprecated**")
	assert.NotContains(t, fabricitem.NewEphemeralResourceMarkdownDescription(typeInfo, false), "**deprecated**")
}
