package b2bcatalog

import (
	"time"

	"github.com/iotames/sitecreator/lib/solutionpacks/b2b-catalog/catalog"
)

// SampleCatalog 返回与任何客户无关的干净样例目录，用于全新 Project 安装与端到端验证。
// 所有样例产品均为虚构通用数据，不包含 Jianye 品牌、产品记录或声明。
func SampleCatalog() *catalog.Catalog {
	products := []catalog.Product{
		{
			Key: "sample-poplin", SKU: "SAMPLE-POPLIN-001", Title: "Sample Cotton Poplin",
			CategoryKeys: []string{"shirting"}, Attributes: map[string]string{"weave": "plain", "season": "all"},
			Measurements: []catalog.Measurement{
				{Key: "fabric.width.total", Name: "Total width", Value: "150", Unit: "cm", Basis: catalog.BasisSupplierDeclared, Verification: catalog.VerificationUnverified},
				{Key: "fabric.weight", Name: "Weight", Value: "120", Unit: "gsm", Basis: catalog.BasisMeasured, Verification: catalog.VerificationVerified,
					Evidence: []catalog.Evidence{{Source: "lab-report", Reference: "LAB-0001", Confidence: "high", Status: "verified"}}},
			},
			SampleAvailable: true, MOQ: "300 m",
		},
		{
			Key: "sample-linen-blend", SKU: "SAMPLE-LINEN-002", Title: "Sample Linen Blend",
			CategoryKeys: []string{"dress"}, Attributes: map[string]string{"weave": "plain", "season": "summer"},
			Measurements: []catalog.Measurement{
				{Key: "fabric.width.total", Name: "Total width", Value: "140", Unit: "cm", Basis: catalog.BasisSupplierDeclared, Verification: catalog.VerificationUnverified},
			},
			SampleAvailable: false, MOQ: "500 m",
		},
	}
	built, err := catalog.NewCatalog(products)
	if err != nil {
		panic(err)
	}
	return built
}

// SampleInquiry 返回引用样例产品的一条通用询盘。
func SampleInquiry(productKey string) catalog.Inquiry {
	return catalog.Inquiry{
		ID: "inq-sample-001", ProductKey: productKey,
		Contact: catalog.Contact{Name: "Sample Buyer", Email: "buyer@example.com", Company: "Sample Trading", Country: "US", Locale: "en-US"},
		Message: "Please share sample availability and MOQ.", Quantity: "300 m", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}
