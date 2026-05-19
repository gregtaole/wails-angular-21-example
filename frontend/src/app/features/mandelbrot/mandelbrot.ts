import {
  AfterViewInit,
  Component,
  ElementRef,
  inject,
  linkedSignal,
  signal,
  viewChild,
} from "@angular/core"
import { CoordinateSystem, MandelbrotService } from "@bindings/fractals/index"
import { argbFromRgb } from "@material/material-color-utilities"
import { ViewportService } from "../../shared/services/viewport.service"
import {} from "@wailsio/runtime"

type MandelbrotRenderSettings = {
  maxIter: number
  numColors: number
  colors?: number[]
}

const DEFAULT_CS: CoordinateSystem = {
  xMin: -2,
  xMax: 0.47,
  yMin: -1.12,
  yMax: 1.12,
}

@Component({
  selector: "app-mandelbrot",
  imports: [],
  templateUrl: "./mandelbrot.html",
})
export class Mandelbrot implements AfterViewInit {
  private readonly viewportService = inject(ViewportService)

  private readonly canvas = viewChild.required<ElementRef<HTMLCanvasElement>>("canvas")

  protected readonly settings = signal<MandelbrotRenderSettings>({
    maxIter: 2048,
    numColors: 1024,
    colors: undefined,
  })

  private readonly palette = linkedSignal(() => {
    const numColors = this.settings().numColors
    const colors = this.settings().colors

    if (!colors) {
      return this.defaultPalette(numColors)
    }

    return this.hctPalette(numColors, colors)
  })

  private readonly cs = signal<CoordinateSystem>(DEFAULT_CS)
  protected readonly renderTime = signal<number>(0)

  private ctx?: CanvasRenderingContext2D = undefined

  async ngAfterViewInit() {
    this.ctx = this.canvas().nativeElement.getContext("2d", { alpha: false }) ?? undefined
    if (!this.ctx) throw new Error("canvas rendering context not available")
    await this.draw(this.ctx)
  }

  private async draw(ctx: CanvasRenderingContext2D) {
    const width = this.width()
    const height = this.height()
    const maxIter = 512
    const palette = this.palette()
    const cs = this.cs()

    const start = performance.now()
    const buf = await MandelbrotService.Render(
      width,
      height,
      maxIter,
      cs,
      Array.from(palette),
      false,
    )
    if (!buf) return
    const stop = performance.now()
    this.renderTime.set(stop - start)
    console.log(`mandelbrot render time=${stop - start}ms`)

    const img = new ImageData(new Uint8ClampedArray(Uint8Array.fromBase64(buf)), width, height)
    ctx.putImageData(img, 0, 0)
  }

  private defaultPalette(n: number) {
    const data = new Uint32Array(n)
    for (let i = 0; i < n; i++) {
      const t = i / n
      const r = Math.round(8.5 * (1 - t) * (1 - t) * (1 - t) * t * 255)
      const g = Math.round(15 * (1 - t) * (1 - t) * t * t * 255)
      const b = Math.round(9 * (1 - t) * t * t * t * 255)

      data[i] = argbFromRgb(r, g, b)
    }
    return data
  }

  private hctPalette(n: number, colors: number[]) {
    console.log("not implemented")
    return new Uint32Array(n)
  }

  protected async rerender() {
    if (!this.ctx) return
    await this.draw(this.ctx)
    console.log("rerendered")
  }

  protected zoom(event: WheelEvent) {
    const scaleFactor = 1.5
    const scaling = event.deltaY > 0 ? 1 + scaleFactor : 1 / (1 + scaleFactor)
    this.updateCoordinateSystem(scaling, event.offsetX, event.offsetY)
    if (!this.ctx) return
    this.draw(this.ctx)
  }

  private updateCoordinateSystem(scaling: number, x: number, y: number) {
    const cs = this.cs()
    const [x0, y0] = this.remap(x, y, this.width(), this.height(), cs)

    cs.xMin = x0 + (cs.xMin - x0) * scaling
    cs.xMax = x0 + (cs.xMax - x0) * scaling
    cs.yMax = y0 + (cs.yMax - y0) * scaling
    cs.yMin = y0 + (cs.yMin - y0) * scaling

    this.cs.set(cs)
  }

  private remap(
    x: number,
    y: number,
    width: number,
    height: number,
    cs: CoordinateSystem,
  ) {
    return [x / width * (cs.xMax - cs.xMin) + cs.xMin, y / height * (cs.yMax - cs.yMin) + cs.yMin]
  }

  get width() {
    return this.viewportService.width
  }

  get height() {
    return this.viewportService.height
  }
}
