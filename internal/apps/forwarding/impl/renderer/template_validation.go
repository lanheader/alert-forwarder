package renderer

import (
	"fmt"

	"alert-forwarder/internal/runtimecfg"
)

func ValidateRuntimeTemplateSyntax(settings runtimecfg.RuntimeSettings) error {
	if err := validateTemplateString(settings.MessageTitleTemplate); err != nil {
		return fmt.Errorf("message_title_template: %w", err)
	}
	if err := validateTemplateString(settings.MessageBodyTemplate); err != nil {
		return fmt.Errorf("message_body_template: %w", err)
	}
	for idx, profile := range settings.RuntimeProfiles {
		if err := validateTemplateString(profile.MessageTitleTemplate); err != nil {
			return fmt.Errorf("runtime_profiles[%d].message_title_template: %w", idx, err)
		}
		if err := validateTemplateString(profile.MessageBodyTemplate); err != nil {
			return fmt.Errorf("runtime_profiles[%d].message_body_template: %w", idx, err)
		}
	}

	return nil
}
