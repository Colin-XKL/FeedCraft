package adapter

import (
	"FeedCraft/internal/util"
	"fmt"
	"strings"

	"github.com/tmc/langchaingo/llms"
)

// CallLLMUsingContext using openai compatible api
func CallLLMUsingContext(prompt, context string, option util.ContentProcessOption) (string, error) {
	processedContext := util.ProcessContent(context, option)
	var diagrams inlineSVGPlaceholders
	if option.PreserveInlineSVG {
		processedContext, diagrams = protectInlineSVG(processedContext, prompt)
		if len(diagrams.markup) != 0 {
			prompt += "\nPreserve each " + diagrams.prefix + "N]] placeholder exactly once and at its original position. Each placeholder represents an inline image.\n"
		}
	}
	// Remove backticks to avoid breaking the markdown code block
	processedContext = strings.ReplaceAll(processedContext, "`", "")

	finalPrompt := fmt.Sprintf("%s \n```\n%s\n```", prompt, processedContext)
	cacheKey := fmt.Sprintf("llm_call_%s_%s", util.GetTextContentHash(finalPrompt), llmCallTemperatureCachePart(option))
	if len(diagrams.markup) != 0 {
		cacheKey += "_svg_" + util.GetTextContentHash(context)
	}
	valFunc := func() (string, error) {
		var callOptions []llms.CallOption
		if option.Temperature != nil {
			callOptions = append(callOptions, llms.WithTemperature(*option.Temperature))
		}
		output, err := SimpleLLMCallWithOptions(UseDefaultModel, finalPrompt, callOptions...)
		if err != nil || len(diagrams.markup) == 0 {
			return output, err
		}
		return diagrams.restore(output)
	}
	return util.CachedFunc(cacheKey, valFunc)
}

func llmCallTemperatureCachePart(option util.ContentProcessOption) string {
	if option.Temperature == nil {
		return "default-temperature"
	}
	return fmt.Sprintf("temperature:%g", *option.Temperature)
}
