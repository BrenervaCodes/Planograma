import { productName } from '../../app/config/brand'

export function Brand() {
  return (
    <span className="brand" aria-label={productName}>
      <span className="brand__symbol" aria-hidden="true">
        <span />
        <span />
        <span />
      </span>
      <span className="brand__word" aria-hidden="true">
        {productName.toLowerCase()}
        <span>.</span>
      </span>
    </span>
  )
}
