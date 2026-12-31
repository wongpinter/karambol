import { Mesh, MeshGeometry, Shader, UniformGroup } from 'pixi.js';
import { quatIdentity } from '../game/quaternion';
import { ballSurfaceTexture } from './ballTextures';

/**
 * Sphere-impostor ball rendering.
 *
 * Each ball is a single quad shaded as a sphere: the fragment shader turns
 * the quad coordinate into a world-space surface normal, rotates it into the
 * ball's body frame with the physics orientation quaternion, samples the
 * cube-face atlas at that direction, and lights the result. The number disc
 * therefore rolls and spins exactly as the physics orientation does.
 */

const VERTEX = `#version 300 es
in vec2 aPosition;
in vec2 aUV;
out vec2 vUV;

uniform mat3 uProjectionMatrix;
uniform mat3 uWorldTransformMatrix;
uniform mat3 uTransformMatrix;

void main() {
  vUV = aUV;
  mat3 mvp = uProjectionMatrix * uWorldTransformMatrix * uTransformMatrix;
  gl_Position = vec4((mvp * vec3(aPosition, 1.0)).xy, 0.0, 1.0);
}`;

const FRAGMENT = `#version 300 es
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif

in vec2 vUV;
out vec4 finalColor;

uniform sampler2D uTexture;
uniform vec4 uOrient; // unit quaternion [x, y, z, w], body -> world
uniform vec4 uColor;
uniform vec4 uWorldColorAlpha;

const float FACE = 128.0;
const vec2 ATLAS = vec2(384.0, 256.0);

// The orientation quaternion maps body vectors to world vectors; apply its
// conjugate to bring the world-space surface normal into the body frame.
vec3 rotateByConj(vec4 q, vec3 v) {
  vec3 qv = vec3(-q.x, -q.y, -q.z);
  float w = q.w;
  vec3 t = 2.0 * cross(qv, v);
  return v + w * t + cross(qv, t);
}

// Gnomonic cube-face lookup matching the FACES table in ballTextures.ts.
vec2 cubeAtlasUv(vec3 d) {
  vec3 ad = abs(d);
  float face;
  vec2 uv;
  if (ad.z >= ad.x && ad.z >= ad.y) {
    if (d.z >= 0.0) {
      face = 0.0;
      uv = vec2(d.x, d.y) / d.z;
    } else {
      face = 1.0;
      uv = vec2(d.x, -d.y) / -d.z;
    }
  } else if (ad.x >= ad.y) {
    if (d.x >= 0.0) {
      face = 2.0;
      uv = vec2(-d.z, d.y) / d.x;
    } else {
      face = 3.0;
      uv = vec2(d.z, d.y) / -d.x;
    }
  } else {
    if (d.y >= 0.0) {
      face = 4.0;
      uv = vec2(d.x, -d.z) / d.y;
    } else {
      face = 5.0;
      uv = vec2(d.x, d.z) / -d.y;
    }
  }
  vec2 inFace = clamp(uv * 0.5 + 0.5, vec2(0.5 / FACE), vec2(1.0 - 0.5 / FACE));
  float col = mod(face, 3.0);
  float row = floor(face / 3.0);
  return (vec2(col, row) * FACE + inFace * FACE) / ATLAS;
}

void main() {
  vec2 p = vUV * 2.0 - 1.0;
  float r = length(p);
  float aa = max(fwidth(r), 1e-4);
  float alpha = 1.0 - smoothstep(1.0 - aa * 1.4, 1.0, r);
  if (alpha <= 0.002) discard;

  // Orthographic top-down view: the sphere point at screen offset p is
  // (p.x, p.y, +sqrt(1 - r^2)) in table/world coordinates (+Z toward camera).
  vec3 nWorld = vec3(p.x, p.y, sqrt(max(0.0, 1.0 - r * r)));
  vec3 nBody = normalize(rotateByConj(uOrient, nWorld));
  vec3 albedo = texture(uTexture, cubeAtlasUv(nBody)).rgb;

  vec3 lightDir = normalize(vec3(-0.42, -0.5, 0.76));
  vec3 halfVec = normalize(lightDir + vec3(0.0, 0.0, 1.0));
  float diffuse = clamp(dot(nWorld, lightDir), 0.0, 1.0);
  float spec = pow(max(dot(nWorld, halfVec), 0.0), 42.0) * 0.5;
  float limb = mix(0.72, 1.0, smoothstep(0.0, 0.55, nWorld.z));
  vec3 color = albedo * (0.5 + 0.55 * diffuse) * limb + vec3(spec);

  finalColor = vec4(color * alpha, alpha) * uColor * uWorldColorAlpha;
}`;

const geometry = new MeshGeometry({
  positions: new Float32Array([-1, -1, 1, -1, 1, 1, -1, 1]),
  uvs: new Float32Array([0, 0, 1, 0, 1, 1, 0, 1]),
  indices: new Uint32Array([0, 1, 2, 0, 2, 3]),
});

export interface BallMesh {
  /** The renderable node; position it like any other Pixi child. */
  node: Mesh<MeshGeometry, Shader>;
  setOrientation(q: readonly number[] | null | undefined): void;
}

/**
 * Builds a rotating ball visual with `radiusUnits` radius in local art units.
 */
export function createBallMesh(ballId: number, radiusUnits: number): BallMesh {
  const orient = new UniformGroup({
    uOrient: { value: new Float32Array([0, 0, 0, 1]), type: 'vec4<f32>' },
  });
  const shader = Shader.from({
    gl: { vertex: VERTEX, fragment: FRAGMENT },
    resources: {
      uTexture: ballSurfaceTexture(ballId).source,
      uOrient: orient,
    },
  });
  const node = new Mesh({ geometry, shader });
  node.scale.set(radiusUnits);
  node.label = `ball-${ballId}`;
  return {
    node,
    setOrientation(q) {
      const v = orient.uniforms.uOrient as Float32Array;
      const src = q && q.length >= 4 ? q : quatIdentity();
      const x = src[0];
      const y = src[1];
      const z = src[2];
      const w = src[3];
      const len = Math.hypot(x, y, z, w);
      if (!Number.isFinite(len) || len < 1e-9) {
        v[0] = 0;
        v[1] = 0;
        v[2] = 0;
        v[3] = 1;
        return;
      }
      v[0] = x / len;
      v[1] = y / len;
      v[2] = z / len;
      v[3] = w / len;
    },
  };
}
