package forwarding

// DeliveryResult 描述一次告警请求的接收数量与各渠道成功投递数量。
type DeliveryResult struct {
	Received  int            `json:"received"`
	Delivered map[string]int `json:"delivered"`
}
