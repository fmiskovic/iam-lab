package dev.iamfilip.lab;

import org.jboss.logging.Logger;
import org.keycloak.authentication.AuthenticationFlowContext;
import org.keycloak.authentication.authenticators.conditional.ConditionalAuthenticator;
import org.keycloak.models.KeycloakSession;
import org.keycloak.models.RealmModel;
import org.keycloak.models.UserModel;

/**
 * True when the request arrived with the network zone header the internal reverse proxy sets,
 * or, with "negate", when it didn't. Keycloak has no built-in condition on the network, so the
 * proxy decides and this condition reads its verdict.
 *
 * <p>This only works if every path to Keycloak overwrites or removes the header, and nothing
 * reaches Keycloak around the proxies.
 */
final class NetworkZoneCondition implements ConditionalAuthenticator {

    static final NetworkZoneCondition SINGLETON = new NetworkZoneCondition();

    private static final Logger LOG = Logger.getLogger(NetworkZoneCondition.class);

    private NetworkZoneCondition() {
    }

    @Override
    public boolean matchCondition(AuthenticationFlowContext context) {
        NetworkZoneConfig config = NetworkZoneConfig.from(context.getAuthenticatorConfig());
        String value = context.getHttpRequest().getHttpHeaders().getHeaderString(config.header());
        boolean matches = config.matches(value);
        LOG.debugf("%s: %s, zone %s, negate %s -> %s",
                config.header(), value == null ? "(absent)" : value, config.zone(), config.negate(), matches);
        return matches;
    }

    @Override
    public void action(AuthenticationFlowContext context) {
        // Conditions have no form, so there is no action.
    }

    @Override
    public boolean requiresUser() {
        return false;
    }

    @Override
    public void setRequiredActions(KeycloakSession session, RealmModel realm, UserModel user) {
        // Nothing for the user to set up.
    }

    @Override
    public void close() {
        // Stateless singleton.
    }
}
