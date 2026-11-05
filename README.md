# README

<img width="162" height="162" alt="Sprite-0010" src="https://github.com/user-attachments/assets/af006add-ab1d-4a90-9ab7-15a440e65336" />

<img width="324" height="250" alt="poster2" src="https://github.com/user-attachments/assets/96b80efb-8aad-403b-acce-3800d22a3634" />

<video src="https://github.com/user-attachments/assets/95ad0cdb-2660-44df-bb6b-8aa2d490d998" controls autoplay loop muted style="max-width: 100%;"></video>

A simple tool that can be used to generate 3D voxel art based on a 2d pixel art sprite, or generate a fully 3d object
based on provided 4 or 6 sided pixel-art sprite sheet. The output can be saved as a .obj file which can be imported or used
with Blender, Unity, Godot or any other Game Engine or 3D Modelling software. Internally we use simple math algorithms 
to extend a 2D image into a 3D voxel grid without using any AI models so that your actual art is well preserved, but it also comes with 
a downside, which is this method may not be very useful for complicated pixel art styles with varying depths.

This repository builds as a pure-Go CLI named `voxelizer`. The only build dependency is Go. See [Command-line usage](#command-line-usage).

The tree art in the image and video was taken for the demo from here: https://graphscriptdev.itch.io/plant-trees?download

## Modes
<img width="796" height="600" alt="image" src="https://github.com/user-attachments/assets/a8c6dadb-6121-44f7-8630-fd0b9a3c4b82" />

the app supports various generation modes based on the type of sprite input;

- **Single**: Generates a 3D voxel representation based on a single 2D sprite image.
- **Single + Repeated**: Uses a single sprite and repeats it along the 4 sides, and extrudes by a specified depth scale.
- **Dual**: Uses a dual-perspective sprite sheet [FRONT,BACK] to generate the 3D model.
- **Quad**: Generates a full 360-degree 3D object using a 4-sided sprite sheet, used in this order; [LEFT, FRONT, RIGHT, BACK].

### Using Quad Mode
To use the **Quad** mode, you must input a sprite sheet containing 4 directional perspectives. 
The sprite sheet must be laid out horizontally in the following specific order:
1. **Left Side**
2. **Front**
3. **Right Side**
4. **Back**

**Important:** The artwork must be properly centered within each of the 4 faces in the sprite sheet to ensure proper alignment and symmetry when generating the 3D model.
**Note**: You should use animation frame feature of aseprite or similar pixel art editors to generate a horizontal spread sheet, that would be easier to work with.

Example Quad Sprite Sheet:
<img src="demos/sci-Sheet-export.png" alt="Quad Sprite Sheet Example" width="256" height="64">

### Using 6-Sided Mode
It is similar to the quad mode, except it is also inclusive of two more faces top and bottom, in that order;
1. **Left Side**
2. **Front**
3. **Right Side**
4. **Back**
5. **Top Side**
6. **Bottom Side**

So just like the quad sprite sheet, here you would require a 6x1 sprite sheet, instead of a 4x1 sprite sheet.

## Depth Scaling
Depth scaling controls the thickness and depth structure of the generated voxels along the Z-axis.

- **Default Scaling**: The default depth generation creates natural, rounded contours by calculating the thickness based on the sprite's silhouette. This works bethe depth axis to create a solid object.st for rounded or organic objects.
- **Biased Depth Scaling**: You should use biased depth scaling when your object has varying shapes or requires specific depth fine-tuning. This feature allows you to manually adjust (bias) the depth scale at the **top**, **middle**, and **bottom** sections of the sprite, giving you more precise control over the 3D geometry rather than relying solely on the default rounded interpolation.

## [NEW!] Roundness Scaling
Introducing Roundness Adjustment settings that can help you get a more finer control over the curvature of the model.
- Steepness Curve: Adjusting this will determine how chuffy or pointy your model is, unless you want a pointy figure (like a Beyblade for instance) you should keep this low or the default value.
- Base Thickness: This controls the strength of the curvature of your mode, lower value will result in a flat shape and a higher value will make it more round or curvy. Consider the following example:

<img width="350" height="317" alt="image" src="https://github.com/user-attachments/assets/82072806-565d-463c-b70d-0b8ac022c9a0" />
<img width="350" height="317" alt="image" src="https://github.com/user-attachments/assets/c6593efa-2322-469a-9004-b515a781df76" />

[L] Base Thickness: 2.5 (default)
[R] Base Thickness: 3.5

> Note: The Depth Scale also affects the base thickness and ultimately has a say on the curvature of the model too! So you may sometimes need to min-max both the scales together to get the best result.

## [NEW!] Editor Mode
Any reasonable sized-voxel model is now editable, this can be useful for fixing in-accuracies of the model due to the generation process, note that we use simple math algorithms based approach for the generation hence, it is not always perfect and sometimes can be limited, hence the editor mode was added with the hope that this might fix some of these issues.

<img width="700" height="377" alt="image" src="https://github.com/user-attachments/assets/d67d87c7-b800-4798-87fb-a58a07f0d4ec" />

## Download
Checkout https://github.com/GazPrash/2d-to-3d-voxelizer/releases

## Command-line usage

Build and run with Go 1.23 or newer. `frontend/` and `wails.json` are unused leftovers from the original desktop app and are not part of this build.

```bash
go build -o voxelizer .
```

On Windows, name the binary explicitly:

```powershell
go build -o voxelizer.exe .
.\voxelizer.exe -input frames.png -mode quad -depth 1.5 -output character.obj
```

On Linux and macOS:

```bash
./voxelizer -input frames.png -mode quad -depth 1.5 -output character.obj
```

The command reads one PNG sprite sheet, calls the existing generator (`backend.ConvertTo3D`, then `backend.GenerateMesh`), and writes a Wavefront `.obj` plus a sibling `.mtl`. The `.obj` points at that material file with `mtllib <name>.mtl`.

Exit status is `0` when the files are written, `2` when the command line is wrong, and `1` when the sheet or the generation fails. Errors are printed to stderr. Success prints the absolute output paths, the mode, the depth scale, and the face count to stdout.

### Flags

| Flag | Required | Default | Meaning |
| --- | --- | --- | --- |
| `-input` | yes | | Path to a PNG sprite sheet |
| `-mode` | yes | | `quad`, `six`, `single`, or `dual` |
| `-output` | no | `<input stem>.obj` in the current directory | `.obj` path. The `.mtl` is written next to it |
| `-depth` | no | `1` for quad and six, `0.8` for single and dual | Z-axis scale of the finished mesh |
| `-shape` | no | `rounded` | `rounded` or `flat`. Quad and six are forced flat by the generator |
| `-steepness` | no | `0.55` | Rounded steepness curve (capsule power) |
| `-thickness` | no | `2` | Rounded base thickness |
| `-flat-depth` | no | `5` | Voxel depth for a flat single or dual sprite |
| `-voxel-scale` | no | `1` | Voxel size. `1` is one pixel per voxel. Minimum `1` |
| `-repeated` | no | off | Single mode: repeat the front sprite on the back |
| `-biased` | no | off | Rounded single/dual: use the three bias scales |
| `-bias-top` | no | `1` | Top depth multiplier |
| `-bias-middle` | no | `1` | Middle depth multiplier |
| `-bias-bottom` | no | `1` | Bottom depth multiplier |
| `-debug` | no | off | Print generator logs |

`-h` prints this usage text.

### Sprite sheets

Frames sit in one horizontal row and are equal width. The width is divisible by the frame count, the sheet is wider than it is tall, and both sides are at most 1024 pixels.

- `quad`: 4 frames, order **Left, Front, Right, Back**
- `six`: 6 frames, order **Left, Front, Right, Back, Top, Bottom**
- `dual`: 2 frames, order **Front, Back**
- `single`: one sprite

Quad and six use the generator's flat extrusion of half a frame. `-depth` still scales that mesh on Z. Steepness, thickness, flat depth, and bias apply to single and dual.

Demo sheet in this repo (128×32, four 32×32 frames):

```bash
./voxelizer -input demos/sci-Sheet-export.png -mode quad -depth 1.5 -output character.obj
```

```powershell
.\voxelizer.exe -input demos\sci-Sheet-export.png -mode quad -depth 1.5 -output character.obj
```

## Upcoming (???) Features and Improvements
I currently have a lot of ideas regarding what's next for this app, top of my head here are the few things that i will be focusing on in the coming future;
- ~~Provide an alternative option to the user to generate `.obj` and `.mtl` texture file seperately~~ DONE!
- ~~Add a minimal 3D editor in the viewer tab, so users can fix some in-accuracies generated by the coverter.~~ DONE!

Feel free to request or suggest something in Issues.
