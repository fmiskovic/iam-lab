package dev.iamfilip.lab;

import java.util.Map;

import org.keycloak.models.AuthenticatorConfigModel;

/**
 * Configuration of "Condition - network zone": which request header the internal reverse proxy
 * sets, the value it sets, and whether the condition is negated.
 *
 * <p>Only an exact match counts as "in the zone". A missing header, an empty one, another value,
 * or the header sent twice (which Keycloak reads as {@code "internal,internal"}) all count as
 * outside. So a path that forgets to set the header asks for more, not less.
 */
record NetworkZoneConfig(String header, String zone, boolean negate) {

    static final String HEADER = "header";
    static final String ZONE = "zone";
    static final String NEGATE = "negate";

    static final String DEFAULT_HEADER = "X-Network-Zone";
    static final String DEFAULT_ZONE = "internal";

    NetworkZoneConfig {
        if (header == null || header.isBlank()) {
            throw new IllegalArgumentException("header must not be blank");
        }
        if (zone == null || zone.isBlank()) {
            throw new IllegalArgumentException("zone must not be blank");
        }
    }

    /** Reads the execution's configuration; unset or blank values fall back to the defaults. */
    static NetworkZoneConfig from(AuthenticatorConfigModel model) {
        Map<String, String> config = model == null || model.getConfig() == null ? Map.of() : model.getConfig();
        return new NetworkZoneConfig(
                valueOrDefault(config.get(HEADER), DEFAULT_HEADER),
                valueOrDefault(config.get(ZONE), DEFAULT_ZONE),
                Boolean.parseBoolean(config.get(NEGATE)));
    }

    /** Whether the condition holds for a request that carried this header value (null: no header). */
    boolean matches(String headerValue) {
        boolean inZone = headerValue != null && zone.equals(headerValue.trim());
        return inZone != negate;
    }

    private static String valueOrDefault(String value, String fallback) {
        return value == null || value.isBlank() ? fallback : value.trim();
    }
}
