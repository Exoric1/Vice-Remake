# VICE Remake

**VICE Remake** is a modified build of the open-source [vice](https://github.com/mmp/vice) air traffic control simulator, with the Remake flight plan editor, `.find`, the CRC-style chat box with `.lasttx`, and the STARS/ERAM marker and top-down changes added. Everything runs locally: no accounts and no keys.

**Installers:** [the latest release](https://github.com/Exoric1/Vice-Remake/releases/latest) — one release carries both platforms:

- **Windows:** `vice.exe` — download it and run it.
- **macOS:** `Vice-Remake-macOS.dmg` (or `Vice-Remake-macOS.zip`). Open the disk image and drag **Vice.app** into **Applications**. On the first download from a browser, macOS may say it cannot check the app for malware: right-click (or Control-click) the app, choose **Open**, then choose **Open** again. You can also allow it in **System Settings → Privacy & Security → Open Anyway**.

The Mac app is **ad-hoc signed**, not signed with an Apple Developer ID and not notarized. The first browser download can still show the warning. Updates from inside the app are warning-free: the app downloads the new macOS zip, replaces itself and restarts the new version. Installed copies keep themselves current: the app checks for a new release when it starts and offers it in a popup.

---

*The rest of this README is from upstream vice.*

![vice icon](https://github.com/mmp/vice/blob/master/cmd/vice/icons/generic/vice-icon-256.png?raw=true)

*A fun folly writing an ATC simulator*. See the [vice website](https://pharr.org/vice) for more information and documentation about how to use vice.

[<img src="https://flathub.org/api/badge?locale=en">](https://flathub.org/en/apps/io.github.mmp.Vice)

[<img src="https://github.com/mmp/vice/actions/workflows/ci.yml/badge.svg">](https://github.com/mmp/vice/actions/workflows/ci.yml)

# Building vice

To build *vice* from scratch:
- First make sure that you have a recent *go* compiler installed: ([go compiler downloads](https://go.dev/dl/))
- Make sure that you have [git lfs](https://git-lfs.com) installed and run `git lfs install`
- Clone the *vice* repository to a folder on your computer. Note that you must use the `--recursive` flag so that you also check out submodules that *vice* requires:
```bash
$ git clone --recursive https://github.com/mmp/vice.git
```

If you accidentally clone *vice* without using `--recursive` (or to update the source tree after a new submodule has been added, run `git submodule update --init --recursive`.

## Windows

To build *vice*, you must also have the *mingw64* compiler installed. Make sure that your `PATH` environment variable includes the *mingw64* `bin` directory.

Next, make sure that [SDL](https://www.libsdl.org) is installed on your system. You may build it from source, though installing prebuilt binaries is easier. You can download [prebuilt binaries](https://github.com/libsdl-org/SDL/releases/download/release-2.24.0/SDL2-devel-2.24.0-mingw.zip) from the [libsdl releases page](https://github.com/libsdl-org/SDL/releases/tag/release-2.24.0).

You will then need to set the following environment variables, with **INSTALL** in the following replaced with the directory where you installed `SDL2-devel`:
  * `CGO_CFLAGS`: `'-I INSTALL/SDL2-2.24.0/x86_64-w64-mingw32/include'`
  * `CGO_CPPFLAGS`: `'-I INSTALL/SDL2-2.24.0/x86_64-w64-mingw32/include'`
  * `CGO_LDFLAGS`: `'-L INSTALL/SDL2-2.24.0/x86_64-w64-mingw32/lib'`

To build *vice*, run the command `./build.bat` from a command shell in the repository directory.

## Mac OSX

If you have [homebrew](https://brew.sh) installed, running `brew install sdl2` will install SDL2. Otherwise, consult your package manager documentation or install [SDL](https://www.libsdl.org) from source.

From a command shell in the repository directory, run `./build.sh` to build a *vice* executable.

## Linux

On Ubuntu, `sudo apt install xorg-dev libsdl2-dev` will install the necessary libraries. Then, from a command shell in the repository directory, run `./build.sh` to build a *vice* executable.

### Vulkan
For better speech to text performance, you can compile vice with vulkan support if you have a vulkan compatible gpu. On Ubuntu, in addition to the above dependencies, install `libvulkan-dev` and then run `./build.sh --vulkan`.

## Docker

Docker can be used to build a binary without installing build time dependencies. To build via docker run `make docker`. Vice will be compiled in a container and then the resulting binary will be copied to your local machine.

## Release Builds

For *vice* releases, there are a few more steps in the build process so that the executable has an icon and that OSX builds are universal binaries that run on both Intel and Apple CPUs. See the scripts in the [osx](https://github.com/mmp/vice/tree/master/osx) and [windows](https://github.com/mmp/vice/tree/master/windows) directories for details. See also the [github workflow for the Windows build](https://github.com/mmp/vice/blob/master/.github/workflows/ci-windows.yml) for details about how the Windows *vice* installer is created.
