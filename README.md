<p align="center">
  <img src="./assets/project-banner.png" width="700" alt="Project Banner"/>
</p>

<div align="center">

<p align="center">
  <img src="./assets/app-screenshot.png" width="700" alt="App Screenshot"/>
</p>

### [Become a Sponsor!](https://dub.sh/tLh3JgA)

</div>

## CliqRelay

An open-source platform that transforms page clicks and interactions into beautiful, step-by-step visual documentation. By coupling a native browser capture extension with a high-performance backend, CliqRelay tracks exact DOM interactions and contextual screenshots thereby instantly automating the heavy lifting of writing technical guides and docs. Capture and refine workflows instantly to help your teams perform at their best.

---

### ☁️ CliqRelay Cloud

Don't want to self-host? CliqRelay Cloud is the hosted version of the platform, no infrastructure required. Sign up, install the extension, and start capturing guides in minutes.

- **Platform**: [Get Started](https://app.cliqrelay.com)
- **Chrome Extension**: [Install from the Chrome Web Store](https://chromewebstore.google.com/detail/cliqrelay/lpflcbiaiffchbkehkningmmckhlibha)

---

### Features

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/auto-written-steps.png" alt="Steps Write Themselves" width="100%" />
      <h4>✍️ Steps Write Themselves</h4>
      <p>Clicks, typing, shortcuts, and page changes automatically become readable step titles like “Click ‘Sign in’” — no writing steps from scratch.</p>
    </td>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/screenshot-for-every-step.png" alt="A Screenshot for Every Step" width="100%" />
      <h4>📸 A Screenshot for Every Step</h4>
      <p>Every action is paired with its own screenshot the moment it happens, so readers see exactly where to click — no snipping tool needed.</p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/live-recording-sessions.png" alt="Live Recording Sessions" width="40%" />
      <h4>🔴 You’re in Control While Recording</h4>
      <p>Start, pause, or cancel from the extension sidepanel and watch steps appear live as you work, so you can catch mistakes before leaving the page.</p>
    </td>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/guide-editor.png" alt="Guide Editor" width="100%" />
      <h4>✏️ Turn a Recording Into a Guide</h4>
      <p>Reorder steps, edit titles and descriptions, and insert headers, tips, callouts, alerts, and code blocks to turn a raw recording into a polished guide.</p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/publish-and-share.png" alt="Publish and Share" width="100%" />
      <h4>🔗 Publish &amp; Share on Your Terms</h4>
      <p>Keep guides private, share them with your team, or publish a public link — with starring, duplicating, archiving, and restore built in.</p>
    </td>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/exports-and-backups.png" alt="Exports and Backups" width="100%" />
      <h4>📦 Exports for Readers, Backups for You</h4>
      <p>Export a polished PDF for readers, or a portable .zip backup you can restore or move to another account or self-hosted instance.</p>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/smart-blur-before-capture.png" alt="Smart Blur Before Capture" width="100%" />
      <h4>✨ Smart Blur, Before Capture</h4>
      <p>Email addresses, phone numbers, and API keys are blurred on the live page before capture — or click any element to blur it manually.</p>
    </td>
    <td width="50%" valign="top">
      <img src="./assets/feature-screenshots/permanent-redaction.png" alt="Permanent Redaction" width="100%" />
      <h4>🎭 Redact After Capture, Permanently</h4>
      <p>Draw blur or solid masks over anything missed in the editor, permanently overwriting the pixels so nothing leaks through shared guides or exports.</p>
    </td>
  </tr>
</table>

---

### Self-Hosting

You can run the full CliqRelay stack locally or on your own infrastructure.

**Prerequisites:**

- [Docker](https://docs.docker.com/engine/install/) and [Docker Compose](https://docs.docker.com/compose/install/)

**1. Start the backend stack:**

```bash
$ docker compose --env-file docker-compose.prod.env -f docker-compose.prod.yml down -v && \
  docker compose --env-file docker-compose.prod.env -f docker-compose.prod.yml build --parallel && \
  docker compose --env-file docker-compose.prod.env -f docker-compose.prod.yml up -d
```

**2. Build the browser extension and install it in Chrome:**

Follow the `apps/extension` project's README for this step. This will enable you to run it as a local extension.

---

### Contributing

Your contributions are welcome! Here's how you can get involved:

- If you find a bug, please [submit an issue](https://github.com/CliqRelay/cliqrelay/issues).
- Set up your development environment by following our [Contribution Guide](./.github/CONTRIBUTING.md).
- Contribute code by making a [pull request](https://github.com/CliqRelay/cliqrelay/) to enhance features, improve user experience, or fix issues.

---

### Support & Community

Join our growing community for support, discussions, and updates:

- [Discord Server](https://discord.gg/FBM65P7GpZ)

---
