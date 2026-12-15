package gameplay

// Product IDs 1/2 retain existing entitlements; 3 is an alternative price for
// tier 1, and 4 supplies the coupon expected by the native anniversary screen.
func anniversaryFundDefinition() ActivityDefinition {
	return activityDefinitionByID(808)
}

func decorateAnniversaryFund(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	dc["md5"] = dc["md5"].(string) + "-anniversary-v1"
	cc := dc["commonConfig"].(map[string]any)
	for _, raw := range cc["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		switch row["id"].(int64) {
		case 1:
			row["shopType"] = 310
		case 3:
			row["shopType"] = 311
		case 4:
			row["shopType"] = 312
		}
	}
}
