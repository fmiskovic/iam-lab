package dev.iamfilip.lab;

import java.util.List;

import org.keycloak.Config;
import org.keycloak.authentication.authenticators.conditional.ConditionalAuthenticator;
import org.keycloak.authentication.authenticators.conditional.ConditionalAuthenticatorFactory;
import org.keycloak.models.AuthenticationExecutionModel.Requirement;
import org.keycloak.models.KeycloakSessionFactory;
import org.keycloak.provider.ProviderConfigProperty;
import org.keycloak.provider.ProviderConfigurationBuilder;

/** Registers "Condition - network zone" (provider ID {@value #PROVIDER_ID}). */
public final class NetworkZoneConditionFactory implements ConditionalAuthenticatorFactory {

    public static final String PROVIDER_ID = "conditional-network-zone";

    private static final Requirement[] REQUIREMENT_CHOICES = {Requirement.REQUIRED, Requirement.DISABLED};

    private static final List<ProviderConfigProperty> CONFIG_PROPERTIES = ProviderConfigurationBuilder.create()
            .property()
            .name(NetworkZoneConfig.HEADER)
            .label("Header")
            .helpText("Request header the internal reverse proxy sets. Every other path must remove it.")
            .type(ProviderConfigProperty.STRING_TYPE)
            .defaultValue(NetworkZoneConfig.DEFAULT_HEADER)
            .add()
            .property()
            .name(NetworkZoneConfig.ZONE)
            .label("Zone")
            .helpText("Value of the header for requests from the internal network.")
            .type(ProviderConfigProperty.STRING_TYPE)
            .defaultValue(NetworkZoneConfig.DEFAULT_ZONE)
            .add()
            .property()
            .name(NetworkZoneConfig.NEGATE)
            .label("Negate output")
            .helpText("When on, the condition is true for requests that did not come from the zone. "
                    + "A missing header counts as not from the zone.")
            .type(ProviderConfigProperty.BOOLEAN_TYPE)
            .defaultValue(false)
            .add()
            .build();

    @Override
    public String getId() {
        return PROVIDER_ID;
    }

    @Override
    public String getDisplayType() {
        return "Condition - network zone";
    }

    @Override
    public String getHelpText() {
        return "Flow is executed only if the request came from (or, negated, not from) the network zone "
                + "that the internal reverse proxy marks with a header.";
    }

    @Override
    public boolean isConfigurable() {
        return true;
    }

    @Override
    public List<ProviderConfigProperty> getConfigProperties() {
        return CONFIG_PROPERTIES;
    }

    @Override
    public Requirement[] getRequirementChoices() {
        return REQUIREMENT_CHOICES.clone();
    }

    @Override
    public boolean isUserSetupAllowed() {
        return false;
    }

    @Override
    public ConditionalAuthenticator getSingleton() {
        return NetworkZoneCondition.SINGLETON;
    }

    @Override
    public void init(Config.Scope config) {
        // No server-wide settings.
    }

    @Override
    public void postInit(KeycloakSessionFactory factory) {
        // Nothing to look up.
    }

    @Override
    public void close() {
        // Nothing to release.
    }
}
