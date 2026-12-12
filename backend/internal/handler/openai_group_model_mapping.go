package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Pool mappings are platform-scoped. Keep the public model until selection.
func (h *OpenAIGatewayHandler) initialChannelMapping(c *gin.Context, apiKey *service.APIKey, routingModel string) service.ChannelMappingResult {
	if compositePoolAttemptPolicyApplies(c, apiKey) {
		return service.ChannelMappingResult{MappedModel: routingModel}
	}
	mapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(c.Request.Context(), apiKey.GroupID, routingModel)
	return mapping
}

func resolveGroupRequestModel(apiKey *service.APIKey, requestedModel string) (string, bool) {
	if apiKey == nil || apiKey.Group == nil {
		return requestedModel, false
	}
	return apiKey.Group.ResolveRequestModel(requestedModel)
}

func effectiveOpenAIForwardModel(routingModel string, groupMapped bool, channelMapping service.ChannelMappingResult) (string, bool) {
	if channelMapping.Mapped {
		return channelMapping.MappedModel, true
	}
	return routingModel, groupMapped
}
