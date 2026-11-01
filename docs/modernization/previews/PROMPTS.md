# Промпты пилотной графики

Инструмент: встроенный `image_gen.imagegen`.
Все пять вызовов использовали `transparent_background=true`.
Изображения оригинала не передавались.

## Центральное здание Рыцарей

```text
Create ONE original raster game sprite: the Central Town Hall of the Knights faction for a browser economic strategy modernization demonstration. New original architecture, not copied or traced from any existing game asset. A modest early-stage medieval human administrative hall: pale limestone walls, dark structural timber, a clearly readable pitched terracotta roof, a compact attached square watch turret, a substantial wooden entrance. Functional civic building, not a royal palace or a new gameplay unit. Elevated orthographic three-quarter isometric view, consistent light from upper left, richly hand-painted realistic fantasy game art, restrained earthy colors, strong clean silhouette legible when reduced to 256 by 256. Single isolated complete building with a small attached grounding shadow, centered with generous transparent padding, base centered on the horizontal axis. Truly transparent alpha background. No ground tile, no scenery, no people, no text, no numbers, no logo, no borders, no interface. Square composition. This is a prototype art-direction asset, not an exact visual reproduction of the source game.
```

## Дерево

```text
Generate ONE original raster resource icon for a browser medieval economic strategy game: Wood (Дерево). Three short cut timber logs bundled neatly, clearly readable fresh end-grain, dark bark, one small green leaf to identify wood. Original illustration, not copied or traced from an existing game. Hand-painted realistic fantasy strategy inventory art, crisp readable silhouette at 64 pixels, warm earthy brown palette, light from upper left matching a town-hall sprite. Slight elevated three-quarter orthographic view. Isolated object, centered square composition with generous empty padding. Truly transparent alpha background. No ground, no terrain tile, no text, no lettering, no number, no logo, no interface frame, no border. This is a prototype art direction asset, not a final inventory export.
```

## Прямой сегмент стены Рыцарей

```text
Use case: stylized-concept
Asset type: original transparent game environment sprite prototype for a browser medieval economic strategy game
Input image: the local knight town-hall pilot is a STYLE REFERENCE ONLY; do not copy its architecture or heraldic motif exactly
Primary request: create ONE straight fortified city wall segment for the Knights faction, designed to connect seamlessly on both ends to matching wall and gate segments
Subject: pale limestone curtain wall with large readable masonry blocks, sturdy dark timber braces, crenellated parapet, modest corner-edge buttresses cropped as connection points; functional defensive structure, no gate and no towers dominating the silhouette
Style/medium: richly hand-painted realistic fantasy strategy game art, crisp production-quality raster sprite
Composition/framing: elevated orthographic three-quarter isometric view matching the reference camera; wide horizontal segment; complete object centered with generous transparent padding; base anchor centered; both ends aligned at the same height and angle for modular assembly
Lighting/mood: neutral daylight from upper left, matching the reference
Color palette: pale warm limestone, dark brown timber, restrained muted blue-gold accents only if structurally appropriate
Materials/textures: readable stone joints, weathered timber, subtle metal fittings
Constraints: genuinely transparent alpha background; strong silhouette legible when reduced to 512x256; original design, not copied or traced from My Lands or any existing game; no ground tile, no landscape, no people, no text, no numbers, no logo, no UI, no border, no watermark; no open or closed gateway in this asset
Avoid: dramatic perspective, front-facing camera, photorealistic scene background, excessive ornaments, standalone castle keep, detached props
```

## Ворота Рыцарей, закрыто

```text
Use case: stylized-concept
Asset type: original transparent game environment sprite prototype for a browser medieval economic strategy game
Input images: Image 1 is the knight town-hall STYLE REFERENCE; Image 2 is the newly generated matching straight wall segment and defines the exact material language, camera angle, wall height, parapet height, end connectors, and lighting
Primary request: create ONE matching fortified city GATE segment for the Knights faction in the CLOSED state
Subject: the same pale limestone curtain wall interrupted by a strong central arched gatehouse; two compact square flanking towers integrated into the wall; a heavy vertical-plank double wooden gate visibly closed inside the arch; dark iron bands, hinges and locking hardware; crenellated parapets; modest blue-and-gold knight banners; functional defense, not a palace
Style/medium: richly hand-painted realistic fantasy strategy game art, crisp production-quality raster sprite
Composition/framing: elevated orthographic three-quarter isometric view exactly compatible with Image 2; wide horizontal 512x256-oriented composition; complete segment centered with transparent padding; base anchor centered; left and right wall ends align to Image 2 for modular assembly
Lighting/mood: neutral daylight from upper left, same as inputs
Materials/textures: large readable pale limestone blocks, weathered dark timber, dark forged iron
Constraints: CLOSED gate is unmistakable and blocks passage; genuinely transparent alpha background; original design, not copied or traced from My Lands or any existing game; no ground tile, no landscape, no moat, no people, no text, no numbers, no logo, no UI, no border, no watermark
Avoid: portcullis floating outside the arch, open doorway, raised gate, huge castle keep, detached props, dramatic perspective, background scenery
```

## Ворота Рыцарей, открыто

```text
Use case: precise-object-edit
Asset type: transparent game environment sprite state variant
Input image: the closed Knights city gate sprite is the EDIT TARGET
Primary request: create the OPEN state of this exact same gate segment
Change only: open the heavy double wooden gate leaves inward against the inside walls so the central archway is visibly clear and passable; show a dark neutral passage through the arch with no scenery; keep the doors themselves visible at the sides as open leaves
Preserve exactly: canvas size, transparent background, camera, perspective, crop, outer silhouette, wall and tower geometry, masonry, crenellations, timber braces, banners, iron hardware, lighting, colors, texture, scale, anchor point, left/right connector positions, and all shadows not caused by the moving gate leaves
Constraints: genuinely transparent alpha outside the structure; the OPEN state must be unmistakable at 50% scale; no people, no vehicle, no landscape or ground added through the opening; no portcullis blocking the passage; no text, numbers, logo, UI, border or watermark; original game art only
Avoid: redesigning the gatehouse, moving towers, changing battlements, changing viewpoint, changing banner shapes, adding a drawbridge or moat
```
