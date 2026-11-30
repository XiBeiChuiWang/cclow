import type { Resource } from "./types";

export type PublicSkillRef = { id: string; revision_id: string };

export interface PublicSkillGroup extends Resource {
  name: string;
  skills: PublicSkillRef[];
}

export function skillWriteKey(keys: Map<string, string>, request: unknown) {
  const fingerprint = JSON.stringify(request);
  const key = keys.get(fingerprint) || crypto.randomUUID();
  keys.set(fingerprint, key);
  return key;
}
