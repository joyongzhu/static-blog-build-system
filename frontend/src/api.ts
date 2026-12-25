export interface Project {
  Source: string
  Title: string
  Theme: string
  LatestOnly?: boolean
  ResourceDirs?: string[]
  Optimize?: boolean
  Repository: string
  Selected: string[]
}
export interface Note {
  Path: string
  Title: string
  Modified: string
  Issue: string
  Draft: boolean
}
export interface Document {
  Text: string
  Revision: string
}
export interface Workspace {
  Project: Project
  Notes: Note[]
  HasOutput: boolean
}
export interface Theme {
  ID: string
  Name: string
  URL: string
  Revision: string
}
export interface Record {
  Time: string
  Repository: string
  Result: string
  Commit: string
  LatestOnly: boolean
  Articles: number
  Files: number
}
export interface Asset {
  Article: string
  Reference: string
  File: string
  Hash: string
  Issue: string
  Bytes: number
  Remote: boolean
  Duplicate: boolean
}
export interface Report {
  Items: Asset[]
  Unique: number
  Bytes: number
  Problems: number
  Duplicates: number
}
interface Bridge {
  Themes(): Promise<Theme[]>
  Install(link: string): Promise<Theme>
  Trial(p: Project): Promise<string>
  History(): Promise<Record[]>
  Directory(remove: string): Promise<string[]>
  Resources(p: Project): Promise<Report>
  Load(): Promise<Workspace>
  Choose(): Promise<Workspace>
  Save(p: Project): Promise<void>
  Read(name: string): Promise<Document>
  Edit(name: string, d: Document): Promise<Document>
  Dirty(value: boolean): Promise<void>
  Stop(): Promise<void>
  Open(name: string, mode: 'external' | 'locate' | 'output'): Promise<void>
  Run(p: Project, action: string, name: string, text: string): Promise<{ Message: string; URL: string }>
}
declare global {
  interface Window {
    go: { main: { App: Bridge } }
  }
}
export const api = () => window.go.main.App
