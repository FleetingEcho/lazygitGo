package app

import "strings"

// effectExample is the effect the prompt shows, and the one the dialog offers to
// start from.
const effectExample = `package main

var Time float
var Size vec2
var Amount float

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

// Small lights that rise slowly and breathe.
func Effect(pos vec2) vec4 {
	color := vec3(0)
	alpha := 0.0
	for i := 0; i < 3; i++ {
		cell := 90.0 + 50.0*float(i)
		p := pos + vec2(20*sin(Time*0.2+float(i)), Time*(14+8*float(i)))
		id := floor(p / cell)
		at := (id + 0.25 + 0.5*vec2(hash(id), hash(id+7.3))) * cell
		glow := smoothstep(9.0, 0.0, length(p-at)) * step(hash(id+3.1), 0.4*Amount)
		glow *= 0.5 + 0.5*sin(Time*1.5+hash(id)*6.28)
		color += mix(vec3(0.4, 0.7, 1), vec3(1, 0.7, 0.9), hash(id+1.7)) * glow
		alpha += glow
	}
	return vec4(color/max(alpha, 0.001), alpha*0.8)
}
`

// effectPrompt is what an assistant is asked for an effect. It is in English, for
// the terms of the language to stand as they are.
func effectPrompt(wish string) string {
	wish = strings.TrimSpace(wish)
	if wish == "" {
		wish = "(describe the effect here, for example: fish swimming slowly under water)"
	}
	return `Write an animated background effect for a desktop app. The effect I want:

` + wish + `

It is a fragment shader in Kage, the shading language of Ebitengine, which has Go's syntax. Answer with one code block that holds the whole file and nothing else.

Entry point:
- package main
- func Effect(pos vec2) vec4 returns the color of one point. pos is in logical pixels from the top left corner of the window, and y grows downward.
- Return vec4(red, green, blue, alpha), each from 0 to 1. The color is NOT multiplied by alpha. Where there is nothing to see, alpha is 0: the window's own color shows through.
- Do not write a function named Fragment.

Inputs, declared at the top as shown. There are no others:
- var Time float    // seconds, always growing
- var Size vec2     // the window's size in logical pixels
- var Dark float    // 1 in a dark theme, 0 in a light one
- var Amount float  // how much of the effect to show, 1 is usual, from 0.25 to 3
- var Accent vec3   // the theme's accent color

Rules of the language:
- Types are bool, int, float, vec2, vec3, vec4, mat2, mat3, mat4 and arrays such as [4]vec3. There is no struct, slice, map, string, switch, pointer, closure or recursion, and no import.
- Convert with float(i) and int(x). An int and a float do not mix in an expression.
- Every loop is for i := 0; i < 8; i++ with fixed numbers as its bounds. Do not assign to i in the loop. break and continue are fine.
- Every variable must be used. There is no ternary operator: use if, mix or step.
- Package level variables are only the inputs above. Constants are fine.
- Built in: sin cos tan asin acos atan atan2 pow exp log exp2 log2 sqrt inversesqrt abs sign floor ceil fract mod min max clamp mix step smoothstep length distance dot cross normalize reflect. atan takes one argument, atan2(y, x) two.
- There are no textures and no noise function: write a hash and build noise from it.

Make it work well behind text:
- Calm and slow, with soft edges. Keep alpha mostly below 0.6, and no flashing.
- It fills windows of any size, from 600 to 4000 pixels wide.
- It runs for every pixel, 30 times a second. Keep loops short: all loops together, nested ones multiplied, stay below about 60 rounds.
- It never jumps as Time grows.

An example that works:

` + "```go\n" + effectExample + "```\n"
}

// effectFixPrompt asks an assistant to mend its code.
func effectFixPrompt(reason, source string) string {
	return "The app cannot use this effect. It says:\n\n" + reason + "\n\nFix it, keep to the rules from before, and answer with the whole file in one code block.\n\n```go\n" +
		strings.TrimSpace(source) + "\n```\n"
}
