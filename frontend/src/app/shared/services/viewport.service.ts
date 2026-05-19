import { Injectable, signal } from "@angular/core"

@Injectable({
  providedIn: "root",
})
export class ViewportService {
  readonly width = signal<number>(window.innerWidth)
  readonly height = signal<number>(window.innerHeight)
  private readonly obs = new ResizeObserver(entries => {
    this.width.set(entries[0].borderBoxSize[0].inlineSize)
    this.height.set(entries[0].borderBoxSize[0].blockSize)
  })

  constructor() {
    this.obs.observe(document.querySelector("html")!)
  }
}
