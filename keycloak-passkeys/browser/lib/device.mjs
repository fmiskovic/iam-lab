// A device that holds passkeys: a phone, a laptop, a security key. In the lab it's a Chrome
// virtual authenticator, driven over the Chrome DevTools Protocol.
//
// Chrome keeps virtual authenticators per tab. So a device is plugged into every tab it's used
// in, and its passkeys are read back when the tab is done. That is also how one device moves
// from the store browser to the internet browser: the same passkeys, plugged into another tab.
//
// A person confirms on the device only when they mean to (a touch, a PIN, a fingerprint). The
// virtual authenticator does the same: it answers no request until confirm() is called. Without
// that, it would answer the login page's passkey autofill on its own, on every page load.

export class Device {
  #passkeys = [];

  /**
   * A device with a built-in authenticator and a fingerprint reader (or PIN).
   * @param {string} name label for the passkey, which Keycloak asks for at registration
   * @param {object} options
   * @param {boolean} options.synced whether its passkeys are synced (backup eligible and backed up)
   */
  constructor(name, { synced = false } = {}) {
    this.name = name;
    this.synced = synced;
  }

  get passkeyCount() {
    return this.#passkeys.length;
  }

  /**
   * Plugs the device into a tab.
   * @param {object} options
   * @param {boolean} options.userVerified false: the fingerprint or PIN check fails in this tab
   */
  async plugInto(page, { userVerified = true } = {}) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('WebAuthn.enable', { enableUI: false });
    const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
      options: {
        protocol: 'ctap2',
        ctap2Version: 'ctap2_1',
        transport: 'internal',
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: userVerified,
        automaticPresenceSimulation: false,
        defaultBackupEligibility: this.synced,
        defaultBackupState: this.synced,
      },
    });
    for (const credential of this.#passkeys) {
      await cdp.send('WebAuthn.addCredential', { authenticatorId, credential });
    }
    const presence = (enabled) => cdp.send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled });

    return {
      /** Runs an action during which the person confirms on the device. */
      confirm: async (action) => {
        await presence(true);
        try {
          await action();
        } finally {
          await presence(false);
        }
      },
      /** Unplugs the device and keeps the passkeys it holds now. */
      unplug: async () => {
        const { credentials } = await cdp.send('WebAuthn.getCredentials', { authenticatorId });
        this.#passkeys = credentials;
        await cdp.detach();
      },
    };
  }
}
