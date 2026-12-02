# XUYU (formerly WorkShelf)

Disk comparisons show both the largest gains and the largest decreases. Filters apply to individual directories. The unexplained balance is the change in used volume space minus the net change in comparable directories. The diary highlights consecutive growth and links recorded moves or reversals to their receipts, including project and source information where available. Daily sampling settings show allocated history space, earliest expiry and registered external project directories you can enable individually. Their histories survive a disconnection.

The projects homepage shows available disk space and the two most recent sample times. Open More tools → Disk growth to take a baseline or enable daily sampling at a local time (default 09:00). The default retention is 14 local calendar days, adjustable from 7 to 15. The diary records free space at each measurement, the change in used space since the previous local day's last successful sample, and the largest attributable directory increases. A missing day is marked explicitly.

Use the two sample selectors to compare any retained pair. Expand a category, search by project name or path, or filter for decreases. With two new samples, select a directory’s file details to see paths, usage at both endpoints and changes, ranked up to 100 increases and 100 decreases. A move can appear as a path disappearing and another appearing. Measurements read filesystem metadata on the home volume. Summaries, access gaps and compressed file indexes stay local. System and inaccessible space can make the volume-wide change differ from the sum of visible directories.

XUYU brings scattered project files together, organizes them using editable work-type templates, and keeps a record of changes. Desktop organization moves files and records operations that can be undone. The current interface is primarily in Chinese.

[中文](README.md) · [Installation and updates](docs/INSTALL.md) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Downloads](https://github.com/kaxi9527/XUYU-app/releases)

On first use, XUYU explains which locations it needs and asks you to check access. You can recheck in Settings; macOS usually remembers grants, but they can change. AI session directories require separate authorization. Model use requires a configured provider and explicit consent where applicable.

Choose an asset matching your operating system and processor from the Releases page. Only assets actually listed there are available. XUYU is distributed outside app stores; see the installation guide for operating-system security prompts and platform limitations.

The desktop organizer moves files. The older `workshelf put` command has different, copy-based behavior; see the Chinese reference in [README.md](README.md). Code repositories and environment directories may be left in place to preserve their internal structure.

## Using XUYU

1. On the welcome screen, choose **organize existing project files** or **manage a new project**. Check access to the listed folders when prompted, or return to Settings later.
2. For an existing project, review the suggested project and source locations. Confirm a work type or choose another; edit the folder template or add your own placement rules as needed.
3. Review the proposed destinations before starting. The organizer moves selected files, keeps the internal structure of supported project folders, and records the operation. Use the operation's undo action to move files back where supported; conflicts and incomplete restores are reported.
4. For a new project, choose a work-type template, edit the folders, and create the project. The project list and file browser let you inspect the result.
5. To include hidden entries such as `.codex`, turn on **show hidden files** in the file browser. Deleting hidden paths requires an additional confirmation.
6. Model and account configuration is in **Settings → Model and accounts**. AI session directories need separate authorization. Review the displayed recipient and consent before enabling features that send session text or project information to a model.

File access is controlled by your operating system and can change. If XUYU reports inaccessible folders, check **Settings → File access**, adjust your system permissions, and retry. Features and background integration vary by platform; the current interface is in Chinese.

Licensed under the [MIT License](LICENSE). Third-party notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
