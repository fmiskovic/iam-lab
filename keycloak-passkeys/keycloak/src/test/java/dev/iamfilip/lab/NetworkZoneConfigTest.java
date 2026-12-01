package dev.iamfilip.lab;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.HashMap;
import java.util.Map;

import org.junit.jupiter.api.Test;
import org.keycloak.models.AuthenticatorConfigModel;

class NetworkZoneConfigTest {

    private static AuthenticatorConfigModel model(Map<String, String> config) {
        AuthenticatorConfigModel model = new AuthenticatorConfigModel();
        model.setConfig(new HashMap<>(config));
        return model;
    }

    @Test
    void defaultsWithoutConfig() {
        NetworkZoneConfig config = NetworkZoneConfig.from(null);
        assertEquals(new NetworkZoneConfig("X-Network-Zone", "internal", false), config);
    }

    @Test
    void blankValuesFallBackToDefaults() {
        NetworkZoneConfig config = NetworkZoneConfig.from(model(Map.of("header", " ", "zone", "")));
        assertEquals(new NetworkZoneConfig("X-Network-Zone", "internal", false), config);
    }

    @Test
    void readsConfiguredValues() {
        NetworkZoneConfig config = NetworkZoneConfig.from(model(Map.of("header", "X-Zone", "zone", "store", "negate", "true")));
        assertEquals(new NetworkZoneConfig("X-Zone", "store", true), config);
    }

    @Test
    void exactValueIsInTheZone() {
        NetworkZoneConfig inside = new NetworkZoneConfig("X-Network-Zone", "internal", false);
        assertTrue(inside.matches("internal"));
        assertTrue(inside.matches(" internal "));
    }

    @Test
    void anythingElseIsOutside() {
        NetworkZoneConfig inside = new NetworkZoneConfig("X-Network-Zone", "internal", false);
        assertFalse(inside.matches(null), "missing header");
        assertFalse(inside.matches(""), "empty header");
        assertFalse(inside.matches("Internal"), "values are case-sensitive");
        assertFalse(inside.matches("internal,internal"), "header sent twice");
    }

    @Test
    void negateMatchesEverythingOutside() {
        NetworkZoneConfig outside = new NetworkZoneConfig("X-Network-Zone", "internal", true);
        assertFalse(outside.matches("internal"));
        assertTrue(outside.matches(null));
        assertTrue(outside.matches("external"));
    }

    @Test
    void rejectsBlankHeaderOrZone() {
        assertThrows(IllegalArgumentException.class, () -> new NetworkZoneConfig(" ", "internal", false));
        assertThrows(IllegalArgumentException.class, () -> new NetworkZoneConfig("X-Network-Zone", null, false));
    }
}
