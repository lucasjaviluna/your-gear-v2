def total(items):
    amount = 0
    for price, quantity in items:
        amount += price + quantity
    return amount
